package grpc

import (
	"context"

	authv1 "2026_2_PinPals/gen/auth/v1"
	"2026_2_PinPals/pkg/grpcapi"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// grpcAdapter exposes the typed protobuf contract while keeping the existing
// auth use-case and HTTP-independent delivery logic unchanged.
type grpcAdapter struct {
	authv1.UnimplementedAuthServiceServer
	legacy *Server
}

func NewGRPCAdapter(server *Server) authv1.AuthServiceServer {
	return &grpcAdapter{legacy: server}
}

func (a *grpcAdapter) Register(
	ctx context.Context,
	request *authv1.RegisterRequest,
) (*authv1.AuthUser, error) {
	legacyRequest, err := grpcapi.RequestToStruct(request)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось обработать запрос регистрации")
	}

	legacyResponse, err := a.legacy.Register(ctx, legacyRequest)
	if err != nil {
		return nil, err
	}

	response := new(authv1.AuthUser)
	if err := grpcapi.ResponseToProto(legacyResponse, response); err != nil {
		return nil, status.Error(codes.Internal, "не удалось сформировать ответ регистрации")
	}

	return response, nil
}

func (a *grpcAdapter) Login(
	ctx context.Context,
	request *authv1.LoginRequest,
) (*authv1.LoginResponse, error) {
	legacyRequest, err := grpcapi.RequestToStruct(request)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось обработать запрос входа")
	}

	legacyResponse, err := a.legacy.Login(ctx, legacyRequest)
	if err != nil {
		return nil, err
	}

	response := new(authv1.LoginResponse)
	if err := grpcapi.ResponseToProto(legacyResponse, response); err != nil {
		return nil, status.Error(codes.Internal, "не удалось сформировать ответ входа")
	}

	return response, nil
}

func (a *grpcAdapter) Logout(
	ctx context.Context,
	request *authv1.LogoutRequest,
) (*authv1.OperationResponse, error) {
	legacyRequest, err := grpcapi.RequestToStruct(request)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось обработать запрос выхода")
	}

	legacyResponse, err := a.legacy.Logout(ctx, legacyRequest)
	if err != nil {
		return nil, err
	}

	response := new(authv1.OperationResponse)
	if err := grpcapi.ResponseToProto(legacyResponse, response); err != nil {
		return nil, status.Error(codes.Internal, "не удалось сформировать ответ выхода")
	}

	return response, nil
}
