package grpc

import (
	"context"

	pinv1 "2026_2_PinPals/gen/pin/v1"
	"2026_2_PinPals/pkg/grpcapi"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

// grpcAdapter exposes PinService through concrete protobuf request/response
// messages. The legacy delivery methods remain the only place that performs
// authentication, validation and use-case orchestration.
type grpcAdapter struct {
	pinv1.UnimplementedPinServiceServer
	legacy *Server
}

func NewGRPCAdapter(server *Server) pinv1.PinServiceServer {
	return &grpcAdapter{legacy: server}
}

func (a *grpcAdapter) ListPins(
	ctx context.Context,
	request *pinv1.ListPinsRequest,
) (*pinv1.PinListResponse, error) {
	response := new(pinv1.PinListResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.ListPins, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetPin(
	ctx context.Context,
	request *pinv1.GetPinRequest,
) (*pinv1.PinResponse, error) {
	response := new(pinv1.PinResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.GetPin, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) CreatePin(
	ctx context.Context,
	request *pinv1.CreatePinRequest,
) (*pinv1.PinResponse, error) {
	response := new(pinv1.PinResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.CreatePin, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) UpdatePin(
	ctx context.Context,
	request *pinv1.UpdatePinRequest,
) (*pinv1.PinResponse, error) {
	response := new(pinv1.PinResponse)
	if err := adaptPinPatchRPC(ctx, request, a.legacy.UpdatePin, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) DeletePin(
	ctx context.Context,
	request *pinv1.DeletePinRequest,
) (*pinv1.OperationResponse, error) {
	response := new(pinv1.OperationResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.DeletePin, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) SearchPins(
	ctx context.Context,
	request *pinv1.SearchRequest,
) (*pinv1.PinCollectionResponse, error) {
	response := new(pinv1.PinCollectionResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.SearchPins, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) SearchDesks(
	ctx context.Context,
	request *pinv1.SearchRequest,
) (*pinv1.DeskCollectionResponse, error) {
	response := new(pinv1.DeskCollectionResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.SearchDesks, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) CreateDesk(
	ctx context.Context,
	request *pinv1.CreateDeskRequest,
) (*pinv1.DeskResponse, error) {
	response := new(pinv1.DeskResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.CreateDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) ListOwnDesks(
	ctx context.Context,
	request *emptypb.Empty,
) (*pinv1.DeskCollectionResponse, error) {
	response := new(pinv1.DeskCollectionResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.ListOwnDesks, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) ListPublicDesks(
	ctx context.Context,
	request *pinv1.UserIDRequest,
) (*pinv1.DeskCollectionResponse, error) {
	response := new(pinv1.DeskCollectionResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.ListPublicDesks, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetDesk(
	ctx context.Context,
	request *pinv1.GetDeskRequest,
) (*pinv1.DeskResponse, error) {
	response := new(pinv1.DeskResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.GetDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetDeskPreview(
	ctx context.Context,
	request *pinv1.GetDeskRequest,
) (*pinv1.PinCollectionResponse, error) {
	response := new(pinv1.PinCollectionResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.GetDeskPreview, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) UpdateDesk(
	ctx context.Context,
	request *pinv1.UpdateDeskRequest,
) (*pinv1.DeskResponse, error) {
	response := new(pinv1.DeskResponse)
	if err := adaptPinPatchRPC(ctx, request, a.legacy.UpdateDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) DeleteDesk(
	ctx context.Context,
	request *pinv1.DeleteDeskRequest,
) (*pinv1.OperationResponse, error) {
	response := new(pinv1.OperationResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.DeleteDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) AddPinToDesk(
	ctx context.Context,
	request *pinv1.DeskPinRequest,
) (*pinv1.OperationResponse, error) {
	response := new(pinv1.OperationResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.AddPinToDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) RemovePinFromDesk(
	ctx context.Context,
	request *pinv1.DeskPinRequest,
) (*pinv1.OperationResponse, error) {
	response := new(pinv1.OperationResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.RemovePinFromDesk, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) AddLike(
	ctx context.Context,
	request *pinv1.PinIDRequest,
) (*pinv1.LikeStatsResponse, error) {
	response := new(pinv1.LikeStatsResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.AddLike, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) RemoveLike(
	ctx context.Context,
	request *pinv1.PinIDRequest,
) (*pinv1.LikeStatsResponse, error) {
	response := new(pinv1.LikeStatsResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.RemoveLike, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetLikeStats(
	ctx context.Context,
	request *pinv1.PinIDRequest,
) (*pinv1.LikeStatsResponse, error) {
	response := new(pinv1.LikeStatsResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.GetLikeStats, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) GetImage(
	ctx context.Context,
	request *pinv1.GetImageRequest,
) (*pinv1.ImageResponse, error) {
	response := new(pinv1.ImageResponse)
	if err := adaptPinRPC(ctx, request, a.legacy.GetImage, response); err != nil {
		return nil, err
	}
	return response, nil
}

func adaptPinPatchRPC(
	ctx context.Context,
	request proto.Message,
	invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error),
	response proto.Message,
) error {
	legacyRequest, err := grpcapi.RequestToStructWithDescriptionNull(request)
	if err != nil {
		return status.Error(codes.Internal, "не удалось обработать PATCH pin-service")
	}

	legacyResponse, err := invoke(ctx, legacyRequest)
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return err
		}
		return status.Error(codes.Internal, "не удалось обработать PATCH pin-service")
	}

	if err := grpcapi.ResponseToProto(legacyResponse, response); err != nil {
		return status.Error(codes.Internal, "не удалось сформировать ответ pin-service")
	}
	return nil
}

func adaptPinRPC(
	ctx context.Context,
	request proto.Message,
	invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error),
	response proto.Message,
) error {
	if err := grpcapi.Adapt(ctx, request, invoke, response); err != nil {
		if _, ok := status.FromError(err); ok {
			return err
		}
		return status.Error(codes.Internal, "не удалось обработать запрос pin-service")
	}
	return nil
}
