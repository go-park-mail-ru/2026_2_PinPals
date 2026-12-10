package websocket

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"2026_2_PinPals/gateway/dto"
	chatv1 "2026_2_PinPals/gen/chat/v1"
)

type websocketClientFrame struct {
	Type      string `json:"type"`
	Body      string `json:"body,omitempty"`
	RelatedTo *int32 `json:"related_to,omitempty"`
}

type websocketMessageEvent struct {
	Type    string          `json:"type"`
	Message dto.MessageHTTP `json:"message"`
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
		return websocketMessageEvent{Type: "message", Message: dto.MessageToHTTP(event.Message.GetMessage())}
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
