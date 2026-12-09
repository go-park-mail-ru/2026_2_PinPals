package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	chatv1 "2026_2_PinPals/gen/chat/v1"

	"github.com/gorilla/websocket"
)

const (
	websocketReadLimit = 20 << 10
	websocketPongWait  = 60 * time.Second
	websocketPingEvery = 54 * time.Second
	websocketWriteWait = 10 * time.Second
)

type websocketClientFrame struct {
	Type      string `json:"type"`
	Body      string `json:"body,omitempty"`
	RelatedTo *int32 `json:"related_to,omitempty"`
}

type websocketMessageEvent struct {
	Type    string      `json:"type"`
	Message messageHTTP `json:"message"`
}

type websocketDeletedEvent struct {
	Type      string `json:"type"`
	ChatID    int    `json:"chat_id"`
	MessageID int    `json:"message_id"`
}

type websocketErrorEvent struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}

func (h *Handler) handleChatWebSocket(w http.ResponseWriter, r *http.Request, chatID int) {
	checkRequest := &chatv1.HasAccessRequest{ChatId: int32(chatID)}
	access, ok := callRPC(h, w, r, checkRequest, func(ctx context.Context, value *chatv1.HasAccessRequest) (*chatv1.HasAccessResponse, error) {
		return h.chat.HasAccess(ctx, value)
	})
	if !ok {
		return
	}
	if !access.GetAllowed() {
		writeError(w, http.StatusNotFound, "чат не найден")
		return
	}
	streamCtx, cancel := h.streamContext(r)
	stream, err := h.chat.Connect(streamCtx)
	if err != nil {
		cancel()
		h.writeGRPCError(w, r, err)
		return
	}
	handshake := &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Handshake{Handshake: &chatv1.ChatHandshake{ChatId: int32(chatID)}}}
	if err := stream.Send(handshake); err != nil {
		cancel()
		h.writeGRPCError(w, r, err)
		return
	}
	upgrader := websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024, CheckOrigin: h.checkWebSocketOrigin}
	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		cancel()
		return
	}
	_ = connection.UnderlyingConn().SetDeadline(time.Time{})
	defer cancel()
	defer connection.Close()
	h.bridgeWebSocket(streamCtx, connection, stream)
}

func (h *Handler) bridgeWebSocket(ctx context.Context, connection *websocket.Conn, stream chatv1.ChatService_ConnectClient) {
	readErrors := make(chan error, 1)
	writeErrors := make(chan error, 1)
	go func() {
		connection.SetReadLimit(websocketReadLimit)
		_ = connection.SetReadDeadline(time.Now().Add(websocketPongWait))
		connection.SetPongHandler(func(string) error {
			return connection.SetReadDeadline(time.Now().Add(websocketPongWait))
		})
		for {
			messageType, payload, err := connection.ReadMessage()
			if err != nil {
				select {
				case readErrors <- err:
				case <-ctx.Done():
				}
				return
			}
			if messageType != websocket.TextMessage {
				continue
			}
			if err := stream.Send(decodeWebSocketPayload(payload)); err != nil {
				select {
				case readErrors <- err:
				case <-ctx.Done():
				}
				return
			}
		}
	}()
	go func() {
		events := make(chan *chatv1.ChatServerFrame, 1)
		receiveErrors := make(chan error, 1)
		go func() {
			for {
				event, err := stream.Recv()
				if err != nil {
					select {
					case receiveErrors <- err:
					case <-ctx.Done():
					}
					return
				}
				select {
				case events <- event:
				case <-ctx.Done():
					return
				}
			}
		}()
		ticker := time.NewTicker(websocketPingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				select {
				case writeErrors <- ctx.Err():
				default:
				}
				return
			case err := <-receiveErrors:
				select {
				case writeErrors <- err:
				default:
				}
				return
			case event := <-events:
				_ = connection.SetWriteDeadline(time.Now().Add(websocketWriteWait))
				if err := connection.WriteJSON(websocketEventToHTTP(event)); err != nil {
					select {
					case writeErrors <- err:
					default:
					}
					return
				}
			case <-ticker.C:
				if err := connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(websocketWriteWait)); err != nil {
					select {
					case writeErrors <- err:
					default:
					}
					return
				}
			}
		}
	}()
	select {
	case <-ctx.Done():
	case <-readErrors:
	case <-writeErrors:
	}
}

func decodeWebSocketPayload(payload []byte) *chatv1.ChatClientFrame {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" || trimmed[0] != '{' {
		return &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Invalid{Invalid: &chatv1.ChatInvalidFrame{}}}
	}
	var input websocketClientFrame
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Invalid{Invalid: &chatv1.ChatInvalidFrame{}}}
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Invalid{Invalid: &chatv1.ChatInvalidFrame{}}}
	}
	if input.Type != "message" {
		return &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Unsupported{Unsupported: &chatv1.ChatUnsupportedFrame{EventType: input.Type}}}
	}
	return &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Message{Message: &chatv1.ChatMessageFrame{Body: input.Body, RelatedTo: input.RelatedTo}}}
}

func websocketEventToHTTP(value *chatv1.ChatServerFrame) any {
	if value == nil {
		return websocketErrorEvent{Type: "error", Error: "не удалось обработать событие"}
	}
	switch event := value.GetEvent().(type) {
	case *chatv1.ChatServerFrame_Message:
		if event.Message == nil || event.Message.GetMessage() == nil {
			return websocketErrorEvent{Type: "error", Error: "не удалось обработать событие"}
		}
		return websocketMessageEvent{Type: "message", Message: messageToHTTP(event.Message.GetMessage())}
	case *chatv1.ChatServerFrame_MessageDeleted:
		if event.MessageDeleted == nil {
			return websocketErrorEvent{Type: "error", Error: "не удалось обработать событие"}
		}
		return websocketDeletedEvent{Type: "message_deleted", ChatID: int(event.MessageDeleted.GetChatId()), MessageID: int(event.MessageDeleted.GetMessageId())}
	case *chatv1.ChatServerFrame_Error:
		if event.Error == nil {
			return websocketErrorEvent{Type: "error", Error: "не удалось обработать событие"}
		}
		return websocketErrorEvent{Type: "error", Error: event.Error.GetError()}
	default:
		return websocketErrorEvent{Type: "error", Error: "не удалось обработать событие"}
	}
}

func (h *Handler) checkWebSocketOrigin(r *http.Request) bool {
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin == "" {
		return true
	}
	for _, allowed := range h.cfg.allowedOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return true
		}
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, r.Host)
}
