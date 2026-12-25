package chat_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"2026_2_PinPals/gateway/handler"
	"2026_2_PinPals/gateway/handler/chat"
	chatv1 "2026_2_PinPals/gen/chat/v1"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestChatWebSocket(t *testing.T) {
	const path = "/api/v1/chats/42/ws"

	rpc := handler.RPC{Logger: slog.Default()}
	denied := handler.Routes{Chats: chat.NewHandler(&chatWebSocketClient{}, rpc, nil).ServeChats}
	request := httptest.NewRequest(http.MethodGet, path, nil)
	recorder := httptest.NewRecorder()
	denied.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound || recorder.Body.String() != `{"error":"чат не найден"}` {
		t.Fatalf("denied WebSocket: status %d, body %s", recorder.Code, recorder.Body.String())
	}

	frames := make(chan *chatv1.ChatClientFrame, 2)
	streamContext := make(chan context.Context, 1)
	events := make(chan *chatv1.ChatServerFrame, 1)
	client := &chatWebSocketClient{allowed: true, frames: frames, streamContext: streamContext, events: events}
	server := httptest.NewServer(handler.Routes{Chats: chat.NewHandler(client, rpc, nil).ServeChats})
	defer server.Close()

	headers := http.Header{"Cookie": {"access_token=test-token"}, "Origin": {server.URL}}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	ctx := <-streamContext
	md, _ := metadata.FromOutgoingContext(ctx)
	if cookies := md.Get("cookie"); len(cookies) != 1 || cookies[0] != "access_token=test-token" {
		t.Fatalf("stream cookie metadata = %v", cookies)
	}
	if handshake := (<-frames).GetHandshake(); handshake.GetChatId() != 42 {
		t.Fatalf("unexpected handshake: %v", handshake)
	}

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"message","body":"hello","related_to":7}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case frame := <-frames:
		message := frame.GetMessage()
		if message.GetBody() != "hello" || message.GetRelatedTo() != 7 {
			t.Fatalf("unexpected message: %v", frame)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("message was not forwarded to the chat stream")
	}

	events <- &chatv1.ChatServerFrame{Event: &chatv1.ChatServerFrame_MessageDeleted{
		MessageDeleted: &chatv1.ChatMessageDeletedEvent{ChatId: 42, MessageId: 7},
	}}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(payload)); got != `{"type":"message_deleted","chat_id":42,"message_id":7}` {
		t.Fatalf("unexpected WebSocket payload: %s", got)
	}
}

type chatWebSocketClient struct {
	chatv1.ChatServiceClient
	allowed       bool
	frames        chan *chatv1.ChatClientFrame
	streamContext chan context.Context
	events        chan *chatv1.ChatServerFrame
}

func (c *chatWebSocketClient) HasAccess(context.Context, *chatv1.HasAccessRequest, ...grpc.CallOption) (*chatv1.HasAccessResponse, error) {
	return &chatv1.HasAccessResponse{Allowed: c.allowed}, nil
}

func (c *chatWebSocketClient) Connect(ctx context.Context, _ ...grpc.CallOption) (chatv1.ChatService_ConnectClient, error) {
	c.streamContext <- ctx
	return &chatWebSocketStream{ctx: ctx, frames: c.frames, events: c.events}, nil
}

type chatWebSocketStream struct {
	chatv1.ChatService_ConnectClient
	ctx    context.Context
	frames chan<- *chatv1.ChatClientFrame
	events <-chan *chatv1.ChatServerFrame
}

func (s *chatWebSocketStream) Send(frame *chatv1.ChatClientFrame) error {
	select {
	case s.frames <- frame:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *chatWebSocketStream) Recv() (*chatv1.ChatServerFrame, error) {
	select {
	case event := <-s.events:
		return event, nil
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}
