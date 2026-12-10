package websocket

import (
	"context"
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

// Bridge relays messages between an upgraded WebSocket and the chat stream.
func Bridge(ctx context.Context, connection *websocket.Conn, stream chatv1.ChatService_ConnectClient) {
	readErrors := make(chan error, 1)
	writeErrors := make(chan error, 1)
	go readMessages(ctx, connection, stream, readErrors)
	go writeEvents(ctx, connection, stream, writeErrors)
	select {
	case <-ctx.Done():
	case <-readErrors:
	case <-writeErrors:
	}
}

func readMessages(ctx context.Context, connection *websocket.Conn, stream chatv1.ChatService_ConnectClient, readErrors chan<- error) {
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
}

func writeEvents(ctx context.Context, connection *websocket.Conn, stream chatv1.ChatService_ConnectClient, writeErrors chan<- error) {
	events := make(chan *chatv1.ChatServerFrame, 1)
	receiveErrors := make(chan error, 1)
	go receiveEvents(ctx, stream, events, receiveErrors)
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
}

func receiveEvents(ctx context.Context, stream chatv1.ChatService_ConnectClient, events chan<- *chatv1.ChatServerFrame, receiveErrors chan<- error) {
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
}
