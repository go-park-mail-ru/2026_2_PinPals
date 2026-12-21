package grpc

import (
	"context"
	"errors"
	"time"

	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/social_service/domain"
	"2026_2_PinPals/social_service/usecase"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	Events grpcmiddleware.EventSource
	pb.UnimplementedSocialServiceServer
	service *usecase.Service
	tokens  *middleware.TokenManager
}

func NewServer(service *usecase.Service, tokens *middleware.TokenManager) *Server {
	return &Server{service: service, tokens: tokens}
}

func socialError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalid), errors.Is(err, domain.ErrInvalidComment), errors.Is(err, domain.ErrInvalidShare):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrForbidden):
		return status.Error(codes.PermissionDenied, "forbidden")
	case errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, domain.ErrConflict):
		return status.Error(codes.AlreadyExists, "conflict")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

func timestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func share(v *domain.Share) *pb.Share {
	return &pb.Share{
		Id:           v.ID,
		ResourceType: v.ResourceType,
		ResourceId:   int32(v.ResourceID),
		CreatedAt:    timestamppb.New(v.CreatedAt),
		ExpiresAt:    timestamp(v.ExpiresAt),
		RevokedAt:    timestamp(v.RevokedAt),
	}
}

func comment(v domain.Comment) *pb.Comment {
	return &pb.Comment{ParentId: v.ParentID, AuthorAvatarUrl: v.AuthorAvatarURL,
		Id:         v.ID,
		PinId:      int32(v.PinID),
		AuthorId:   int32(v.AuthorID),
		AuthorName: v.AuthorName,
		AuthorTag:  v.AuthorTag,
		Body:       v.Body,
		CreatedAt:  timestamppb.New(v.CreatedAt),
		UpdatedAt:  timestamppb.New(v.UpdatedAt),
	}
}

func notification(v domain.Notification) *pb.Notification {
	out := &pb.Notification{ActorAvatarUrl: v.ActorAvatarURL,
		Id:           v.ID,
		Type:         v.Type,
		ResourceId:   v.ResourceID,
		ResourceType: v.ResourceType,
		CommentId:    v.CommentID,
		ActorName:    v.ActorName,
		ActorTag:     v.ActorTag,
		CreatedAt:    timestamppb.New(v.CreatedAt),
		ReadAt:       timestamp(v.ReadAt),
	}
	if v.ActorID != nil {
		id := int32(*v.ActorID)
		out.ActorId = &id
	}
	return out
}

func (s *Server) CreateShare(ctx context.Context, q *pb.CreateShareRequest) (*pb.CreateShareResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	result, err := s.service.CreateShare(ctx, uid, q.ResourceType, int64(q.ResourceId), int(q.ExpiresInHours))
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.CreateShareResponse{
		Share: share(result),
		Token: result.Token,
	}, nil
}

func (s *Server) GetShare(ctx context.Context, q *pb.GetShareRequest) (*pb.GetShareResponse, error) {
	result, err := s.service.GetShare(ctx, q.Token)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.GetShareResponse{
		ShareId:      result.ShareID,
		ResourceType: result.ResourceType,
		ResourceId:   int32(result.ResourceID),
		Title:        result.Title,
		Description:  result.Description,
		ImageUrl:     result.ImageURL,
		OwnerId:      int32(result.OwnerID),
		OwnerName:    result.OwnerName,
		OwnerTag:     result.OwnerTag,
		CreatedAt:    timestamppb.New(result.CreatedAt),
	}, nil
}

func (s *Server) ListShares(ctx context.Context, q *pb.ListSharesRequest) (*pb.ListSharesResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	if q.Limit < 0 || q.Limit > domain.MaxPageSize {
		return nil, socialError(domain.ErrInvalid)
	}
	items, next, err := s.service.ListShares(ctx, uid, int(q.Limit), q.BeforeId)
	if err != nil {
		return nil, socialError(err)
	}
	resp := &pb.ListSharesResponse{NextBeforeId: next}
	for i := range items {
		resp.Items = append(resp.Items, share(&items[i]))
	}
	return resp, nil
}

func (s *Server) RevokeShare(ctx context.Context, q *pb.RevokeShareRequest) (*pb.RevokeShareResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	err = s.service.RevokeShare(ctx, uid, q.ShareId)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.RevokeShareResponse{}, nil
}

func (s *Server) ListComments(ctx context.Context, q *pb.ListCommentsRequest) (*pb.ListCommentsResponse, error) {
	if q.Limit < 0 || q.Limit > domain.MaxPageSize {
		return nil, socialError(domain.ErrInvalid)
	}
	items, next, total, err := s.service.ListComments(ctx, int64(q.PinId), int(q.Limit), q.BeforeId)
	if err != nil {
		return nil, socialError(err)
	}
	resp := &pb.ListCommentsResponse{TotalCount: total, NextBeforeId: next}
	for i := range items {
		resp.Items = append(resp.Items, comment(items[i]))
	}
	return resp, nil
}

func (s *Server) CreateComment(ctx context.Context, q *pb.CreateCommentRequest) (*pb.CreateCommentResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	result, err := s.service.CreateComment(ctx, uid, int64(q.PinId), q.Body, q.ParentId)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.CreateCommentResponse{
		Comment: comment(*result),
	}, nil
}

func (s *Server) UpdateComment(ctx context.Context, q *pb.UpdateCommentRequest) (*pb.UpdateCommentResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	result, err := s.service.UpdateComment(ctx, uid, q.CommentId, q.Body)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.UpdateCommentResponse{
		Comment: comment(*result),
	}, nil
}

func (s *Server) DeleteComment(ctx context.Context, q *pb.DeleteCommentRequest) (*pb.DeleteCommentResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	err = s.service.DeleteComment(ctx, uid, q.CommentId)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.DeleteCommentResponse{}, nil
}

func (s *Server) ListNotifications(ctx context.Context, q *pb.ListNotificationsRequest) (*pb.ListNotificationsResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	if q.Limit < 0 || q.Limit > domain.MaxPageSize {
		return nil, socialError(domain.ErrInvalid)
	}
	items, next, err := s.service.ListNotifications(ctx, uid, int(q.Limit), q.BeforeId)
	if err != nil {
		return nil, socialError(err)
	}
	resp := &pb.ListNotificationsResponse{NextBeforeId: next}
	for i := range items {
		resp.Items = append(resp.Items, notification(items[i]))
	}
	return resp, nil
}

func (s *Server) UnreadCount(ctx context.Context, q *pb.UnreadCountRequest) (*pb.UnreadCountResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	result, err := s.service.UnreadCount(ctx, uid)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.UnreadCountResponse{
		Count: result,
	}, nil
}

func (s *Server) MarkNotificationRead(ctx context.Context, q *pb.MarkNotificationReadRequest) (*pb.MarkNotificationReadResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	err = s.service.MarkNotificationRead(ctx, uid, q.NotificationId)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.MarkNotificationReadResponse{}, nil
}

func (s *Server) MarkAllNotificationsRead(ctx context.Context, q *pb.MarkAllNotificationsReadRequest) (*pb.MarkAllNotificationsReadResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	err = s.service.MarkAllNotificationsRead(ctx, uid)
	if err != nil {
		return nil, socialError(err)
	}
	return &pb.MarkAllNotificationsReadResponse{}, nil
}

func (s *Server) Watch(_ *pb.UnreadCountRequest, stream pb.SocialService_WatchServer) error {
	return grpcmiddleware.Watch(stream, s.tokens, s.Events, func(ctx context.Context, uid int, id int64) (*pb.Notification, error) {
		n, err := s.service.Event(ctx, uid, id)
		if err != nil {
			return nil, socialError(err)
		}
		if n == nil {
			return nil, nil
		}
		return notification(*n), nil
	})
}
