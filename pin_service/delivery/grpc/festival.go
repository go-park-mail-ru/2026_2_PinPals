package grpc

import (
	"context"
	"errors"
	"log/slog"

	pb "2026_2_PinPals/gen/festival/v1"
	d "2026_2_PinPals/pin_service/domain"
	"2026_2_PinPals/pin_service/usecase"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	ts "google.golang.org/protobuf/types/known/timestamppb"
)

type FestivalServer struct {
	pb.UnimplementedFestivalServiceServer
	Service *usecase.Festivals
	Tokens  *middleware.TokenManager
}

func festivalError(e error) error {
	if e == nil {
		return nil
	}
	switch e {
	case d.ErrFestivalInput:
		return status.Error(codes.InvalidArgument, e.Error())
	case d.ErrFestivalForbidden, d.ErrTooNew, d.ErrSelfVote:
		return status.Error(codes.PermissionDenied, e.Error())
	case d.ErrFestivalMissing:
		return status.Error(codes.NotFound, e.Error())
	case d.ErrFestivalClosed, d.ErrDuplicateEntry, d.ErrEntryLimit:
		return status.Error(codes.FailedPrecondition, e.Error())
	}
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return status.FromContextError(e).Err()
	}
	slog.Error("festival operation failed", "error", e)
	return status.Error(codes.Internal, "ошибка фестиваля")
}

func festivalProto(v d.Festival) *pb.Festival {
	f := &pb.Festival{Id: v.ID, Name: v.Name, Description: v.Description, CreatedAt: ts.New(v.CreatedAt), EndsAt: ts.New(v.EndsAt)}
	if v.ClosedAt != nil {
		f.ClosedAt = ts.New(*v.ClosedAt)
	}
	return f
}

func quotaProto(v d.Quota) *pb.Quota {
	return &pb.Quota{Remaining: v.Remaining, EligibleAt: ts.New(v.EligibleAt), CanSubmit: v.CanSubmit, Status: v.Status, Place: v.Place, Reward: v.Reward}
}

func entryProto(p *d.FestivalPin) *pb.Pin {
	if p == nil {
		return nil
	}
	return &pb.Pin{PinId: p.ID, AuthorId: p.AuthorID, Name: p.Name, Author: p.Author, ImageUrl: p.ImageURL, AvatarUrl: p.AvatarURL, PublishedAt: ts.New(p.PublishedAt), Likes: p.Likes, Votes: p.Votes, Voted: p.Voted}
}

func boardProto(rows []d.Rank) []*pb.Rank {
	out := make([]*pb.Rank, 0, len(rows))
	for _, v := range rows {
		out = append(out, &pb.Rank{Place: v.Place, AuthorId: v.AuthorID, Author: v.Author, AvatarUrl: v.AvatarURL, Votes: v.Votes, Wins: v.Wins, Reward: v.Reward, BestPin: entryProto(v.Best)})
	}
	return out
}

func (s *FestivalServer) Create(ctx context.Context, q *pb.CreateRequest) (*pb.Festival, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, true)
	if e != nil {
		return nil, e
	}
	if !q.GetEndsAt().IsValid() {
		return nil, festivalError(d.ErrFestivalInput)
	}
	v, e := s.Service.Create(ctx, uid, d.Festival{Name: q.Name, Description: q.Description, EndsAt: q.EndsAt.AsTime()})
	return festivalProto(v), festivalError(e)
}

func (s *FestivalServer) Close(ctx context.Context, q *pb.IdRequest) (*pb.Festival, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, true)
	if e != nil {
		return nil, e
	}
	v, e := s.Service.Close(ctx, q.Id, uid)
	return festivalProto(v), festivalError(e)
}

func (s *FestivalServer) List(ctx context.Context, q *pb.ListRequest) (*pb.ListResponse, error) {
	rows, e := s.Service.List(ctx, d.FestivalPage{Sort: q.Status, Limit: q.Limit, Offset: q.Offset})
	out := &pb.ListResponse{}
	for _, v := range rows {
		out.Festivals = append(out.Festivals, festivalProto(v))
	}
	return out, festivalError(e)
}

func (s *FestivalServer) Get(ctx context.Context, q *pb.IdRequest) (*pb.Details, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, true, false)
	if e != nil {
		return nil, e
	}
	v, e := s.Service.Details(ctx, q.GetId(), uid)
	if e != nil {
		return nil, festivalError(e)
	}
	out := &pb.Details{Festival: festivalProto(v.Festival)}
	if v.Festival.ClosedAt != nil {
		out.Notice = "Фестиваль завершён. Итоги подведены."
		out.Leaderboard = boardProto(v.Leaderboard)
	}
	if v.Participation != nil {
		out.Participation = quotaProto(*v.Participation)
	}
	return out, nil
}

func (s *FestivalServer) Pins(ctx context.Context, q *pb.PageRequest) (*pb.PinsResponse, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, true, false)
	if e != nil {
		return nil, e
	}
	rows, e := s.Service.Pins(ctx, d.FestivalPage{ID: q.Id, Sort: q.Sort, Limit: q.Limit, Offset: q.Offset}, uid)
	out := &pb.PinsResponse{}
	for i := range rows {
		out.Pins = append(out.Pins, entryProto(&rows[i]))
	}
	return out, festivalError(e)
}

func (s *FestivalServer) Leaderboard(ctx context.Context, q *pb.PageRequest) (*pb.BoardResponse, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, true, false)
	if e != nil {
		return nil, e
	}
	rows, e := s.Service.Board(ctx, d.FestivalPage{ID: q.Id, Limit: q.Limit, Offset: q.Offset}, uid)
	return &pb.BoardResponse{Leaderboard: boardProto(rows)}, festivalError(e)
}

func (s *FestivalServer) Submit(ctx context.Context, q *pb.EntryRequest) (*pb.Quota, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, true)
	if e != nil {
		return nil, e
	}
	v, e := s.Service.Submit(ctx, q.Id, q.PinId, uid)
	return quotaProto(v), festivalError(e)
}

func (s *FestivalServer) Vote(ctx context.Context, q *pb.VoteRequest) (*pb.Ack, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, true)
	if e != nil {
		return nil, e
	}
	return &pb.Ack{}, festivalError(s.Service.Vote(ctx, q.Id, q.PinId, uid, q.Active))
}

func (s *FestivalServer) Withdraw(ctx context.Context, q *pb.EntryRequest) (*pb.Ack, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, true)
	if e != nil {
		return nil, e
	}
	return &pb.Ack{}, festivalError(s.Service.Withdraw(ctx, q.GetId(), q.GetPinId(), uid))
}

func (s *FestivalServer) Me(ctx context.Context, q *pb.MeRequest) (*pb.Profile, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, false)
	if e != nil {
		return nil, e
	}
	v, e := s.Service.Profile(ctx, uid)
	return &pb.Profile{IsAdmin: v.Admin, Coins: v.Coins, Wins: v.Wins}, festivalError(e)
}

func (s *FestivalServer) Remaining(ctx context.Context, q *pb.IdRequest) (*pb.Quota, error) {
	uid, e := grpcmiddleware.UserID(ctx, s.Tokens, false, false)
	if e != nil {
		return nil, e
	}
	v, e := s.Service.Quota(ctx, q.Id, uid)
	return quotaProto(v), festivalError(e)
}

func (s *FestivalServer) PinFestivals(ctx context.Context, q *pb.PinFestivalsRequest) (*pb.PinFestivalsResponse, error) {
	uid, err := grpcmiddleware.UserID(ctx, s.Tokens, true, false)
	if err != nil {
		return nil, err
	}
	v, err := s.Service.PinFestivals(ctx, q.GetPinId(), q.FestivalId, uid)
	if err != nil {
		return nil, festivalError(err)
	}
	return &pb.PinFestivalsResponse{ActiveIds: v.ActiveIDs, ClosedIds: v.ClosedIDs, WithdrawableIds: v.WithdrawableIDs}, nil
}
