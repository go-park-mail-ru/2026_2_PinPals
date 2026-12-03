package grpcbridge

import (
	"context"

	proxyv1 "2026_2_PinPals/gen/proxy/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Dial(
	ctx context.Context,
	address string,
) (*grpc.ClientConn, error) {
	return grpc.NewClient(
		address,
		grpc.WithTransportCredentials(
			insecure.NewCredentials(),
		),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(MaxBodySize),
			grpc.MaxCallRecvMsgSize(MaxBodySize),
		),
	)
}

func NewClient(
	conn grpc.ClientConnInterface,
) proxyv1.HTTPProxyClient {
	return proxyv1.NewHTTPProxyClient(conn)
}
