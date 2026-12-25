package websocket

import (
	"context"
	"net/http"
	"time"

	"2026_2_PinPals/gateway/handler"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Watch bridges a receive-only typed stream. Upgrade only once the service
// has authenticated the caller and installed its subscription.
func Watch[T any](w http.ResponseWriter, r *http.Request, rpc handler.RPC, origin func(*http.Request) bool, open func(context.Context) (grpc.ServerStreamingClient[T], error), convert func(*T) any) {
	ctx, cancel := handler.StreamContext(r)
	defer cancel()
	timer := time.AfterFunc(10*time.Second, cancel)
	defer timer.Stop()
	stream, err := open(ctx)
	if err != nil {
		rpc.WriteGRPCError(w, r, err)
		return
	}
	md, err := stream.Header()
	if err == nil && len(md.Get("ready")) == 0 {
		_, err = stream.Recv()
		if err == nil {
			err = status.Error(codes.Unavailable, "нет подтверждения подписки")
		}
	}
	if err != nil {
		rpc.WriteGRPCError(w, r, err)
		return
	}
	timer.Stop()
	up := websocket.Upgrader{CheckOrigin: origin}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.UnderlyingConn().SetDeadline(time.Time{})
	conn.SetReadLimit(websocketReadLimit)
	_ = conn.SetReadDeadline(time.Now().Add(websocketPongWait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(websocketPongWait)) })
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	go func() {
		tick := time.NewTicker(websocketPingEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(websocketWriteWait)) != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		v, err := stream.Recv()
		if err != nil {
			return
		}
		_ = conn.SetWriteDeadline(time.Now().Add(websocketWriteWait))
		if conn.WriteJSON(convert(v)) != nil {
			return
		}
	}
}
