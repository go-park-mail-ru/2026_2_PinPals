package grpcmiddleware

import (
	"context"
	"time"

	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type EventSource interface {
	Subscribe(int) (<-chan int64, func(), error)
}

// Watch authenticates before sending the readiness header. Long-lived sessions
// are rechecked on every delivery and periodically while idle.
func Watch[T any](stream grpc.ServerStreamingServer[T], tokens *middleware.TokenManager, source EventSource, load func(context.Context, int, int64) (*T, error)) error {
	ctx := stream.Context()
	uid, err := UserID(ctx, tokens, false, false)
	if err != nil {
		return err
	}
	if source == nil {
		return status.Error(codes.Unavailable, "события недоступны")
	}
	ids, stop, err := source.Subscribe(uid)
	if err != nil {
		return status.Error(codes.Unavailable, "события недоступны")
	}
	defer stop()
	if err = stream.SendHeader(metadata.Pairs("ready", "1")); err != nil {
		return err
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		var id int64
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		case v, ok := <-ids:
			if !ok {
				return status.Error(codes.Unavailable, "переподключитесь к событиям")
			}
			id = v
		}
		if _, err = UserID(ctx, tokens, false, false); err != nil {
			return err
		}
		if id == 0 {
			continue
		}
		item, err := load(ctx, uid, id)
		if err != nil {
			return err
		}
		if item != nil {
			if err = stream.Send(item); err != nil {
				return err
			}
		}
	}
}
