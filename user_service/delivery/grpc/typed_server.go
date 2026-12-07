package grpc

import (
	"context"

	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/grpcapi"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

// grpcAdapter is the typed protobuf boundary for UserService. Existing user
// delivery methods remain responsible for authentication, validation and
// mapping to use cases.
type grpcAdapter struct {
	userv1.UnimplementedUserServiceServer
	legacy *Server
}

func NewGRPCAdapter(server *Server) userv1.UserServiceServer {
	return &grpcAdapter{legacy: server}
}

func (a *grpcAdapter) GetMe(
	ctx context.Context,
	request *emptypb.Empty,
) (*userv1.UserResponse, error) {
	response := new(userv1.UserResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.GetMe, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetUser(
	ctx context.Context,
	request *userv1.GetUserRequest,
) (*userv1.PublicUserResponse, error) {
	response := new(userv1.PublicUserResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.GetUser, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) UpdateMe(
	ctx context.Context,
	request *userv1.UpdateMeRequest,
) (*userv1.UserResponse, error) {
	response := new(userv1.UserResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.UpdateMe, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) DeleteMe(
	ctx context.Context,
	request *emptypb.Empty,
) (*userv1.OperationResponse, error) {
	response := new(userv1.OperationResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.DeleteMe, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) SearchUsers(
	ctx context.Context,
	request *userv1.SearchUsersRequest,
) (*userv1.SearchUsersResponse, error) {
	response := new(userv1.SearchUsersResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.SearchUsers, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) Subscribe(
	ctx context.Context,
	request *userv1.UserIDRequest,
) (*userv1.OperationResponse, error) {
	response := new(userv1.OperationResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.Subscribe, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) Unsubscribe(
	ctx context.Context,
	request *userv1.UserIDRequest,
) (*userv1.OperationResponse, error) {
	response := new(userv1.OperationResponse)
	if err := adaptUserRPC(ctx, request, a.legacy.Unsubscribe, response); err != nil {
		return nil, err
	}
	return response, nil
}

func adaptUserRPC(
	ctx context.Context,
	request proto.Message,
	invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error),
	response proto.Message,
) error {
	if err := grpcapi.Adapt(ctx, request, invoke, response); err != nil {
		if _, ok := status.FromError(err); ok {
			return err
		}
		return status.Error(codes.Internal, "не удалось обработать запрос пользователя")
	}
	return nil
}
