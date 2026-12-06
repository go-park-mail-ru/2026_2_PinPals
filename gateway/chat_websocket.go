package gateway

import (
	"bytes"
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
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	websocketReadLimit = 20 << 10
	websocketPongWait  = 60 * time.Second
	websocketPingEvery = 54 * time.Second
	websocketWriteWait = 10 * time.Second
)

func (h *Handler) handleChatWebSocket(
	w http.ResponseWriter,
	r *http.Request,
	chatID int,
) {
	checkPayload, _ := newPayload(
		map[string]any{
			"chat_id": chatID,
		},
	)

	access, ok := h.call(
		w,
		r,
		func(ctx context.Context) (*structpb.Struct, error) {
			return h.chat.HasAccess(ctx, checkPayload)
		},
	)

	if !ok {
		return
	}

	allowed, _ := access.AsMap()["allowed"].(bool)

	if !allowed {
		writeError(
			w,
			http.StatusNotFound,
			"чат не найден",
		)
		return
	}

	streamCtx, cancel := h.streamContext(r)

	stream, err := h.chat.Connect(streamCtx)
	if err != nil {
		cancel()
		h.writeGRPCError(w, r, err)
		return
	}

	handshake, _ := newPayload(
		map[string]any{
			"chat_id": chatID,
		},
	)

	if err := stream.Send(handshake); err != nil {
		cancel()
		h.writeGRPCError(w, r, err)
		return
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     h.checkWebSocketOrigin,
	}

	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		cancel()
		return
	}

	// Сбрасываем HTTP deadlines для установленного WebSocket.
	_ = connection.UnderlyingConn().SetDeadline(time.Time{})

	defer cancel()
	defer connection.Close()

	h.bridgeWebSocket(
		streamCtx,
		connection,
		stream,
	)
}

// bridgeWebSocket передаёт события в обе стороны:
// WebSocket → gRPC и gRPC → WebSocket.
func (h *Handler) bridgeWebSocket(
	ctx context.Context,
	connection *websocket.Conn,
	stream chatv1.ChatService_ConnectClient,
) {
	readErrors := make(chan error, 1)
	writeErrors := make(chan error, 1)

	// Чтение сообщений от браузера.
	go func() {
		connection.SetReadLimit(websocketReadLimit)

		_ = connection.SetReadDeadline(
			time.Now().Add(websocketPongWait),
		)

		connection.SetPongHandler(func(string) error {
			return connection.SetReadDeadline(
				time.Now().Add(websocketPongWait),
			)
		})

		for {
			messageType, payload, err := connection.ReadMessage()

			if err != nil {
				readErrors <- err
				return
			}

			if messageType != websocket.TextMessage {
				continue
			}

			request := decodeWebSocketPayload(payload)

			if err := stream.Send(request); err != nil {
				readErrors <- err
				return
			}
		}
	}()

	// Чтение событий из chat-service.
	go func() {
		events := make(chan *structpb.Struct, 1)
		recvErrors := make(chan error, 1)

		go func() {
			for {
				event, err := stream.Recv()

				if err != nil {
					recvErrors <- err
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
				writeErrors <- ctx.Err()
				return

			case err := <-recvErrors:
				writeErrors <- err
				return

			case event := <-events:
				_ = connection.SetWriteDeadline(
					time.Now().Add(websocketWriteWait),
				)

				if err := connection.WriteJSON(
					event.AsMap(),
				); err != nil {
					writeErrors <- err
					return
				}

			case <-ticker.C:
				if err := connection.WriteControl(
					websocket.PingMessage,
					nil,
					time.Now().Add(websocketWriteWait),
				); err != nil {
					writeErrors <- err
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

func decodeWebSocketPayload(
	payload []byte,
) *structpb.Struct {
	decoder := json.NewDecoder(
		bytes.NewReader(payload),
	)

	decoder.DisallowUnknownFields()

	var value map[string]any

	if err := decoder.Decode(&value); err != nil ||
		value == nil {
		request, _ := newPayload(
			map[string]any{
				"type": "invalid_json",
			},
		)

		return request
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		request, _ := newPayload(
			map[string]any{
				"type": "invalid_json",
			},
		)

		return request
	}

	request, err := newPayload(value)

	if err != nil {
		request, _ = newPayload(
			map[string]any{
				"type": "invalid_json",
			},
		)
	}

	return request
}

func (h *Handler) checkWebSocketOrigin(
	r *http.Request,
) bool {
	origin := strings.TrimRight(
		strings.TrimSpace(r.Header.Get("Origin")),
		"/",
	)

	if origin == "" {
		return true
	}

	for _, allowed := range h.cfg.allowedOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return true
		}
	}

	parsed, err := url.Parse(origin)

	return err == nil &&
		parsed.Host != "" &&
		strings.EqualFold(parsed.Host, r.Host)
}
