package usecase

import (
	"context"
	"time"

	"2026_2_PinPals/social_service/domain"
)

type ShareRepository interface {
	CreateShare(context.Context, int, string, int64, string, *time.Time) (*domain.Share, error)
	ListShares(context.Context, int, int, int64) ([]domain.Share, *int64, error)
	GetShare(context.Context, string) (*domain.ShareView, error)
	RevokeShare(context.Context, int, int64) error
}

type CommentRepository interface {
	ListComments(context.Context, int64, int, int64) ([]domain.Comment, *int64, int64, error)
	CreateComment(context.Context, int, int64, string, *int64) (*domain.Comment, error)
	UpdateComment(context.Context, int, int64, string) (*domain.Comment, error)
	DeleteComment(context.Context, int, int64) error
}

type NotificationRepository interface {
	Event(context.Context, int, int64) (*domain.Notification, error)
	ListNotifications(context.Context, int, int, int64) ([]domain.Notification, *int64, error)
	UnreadCount(context.Context, int) (int64, error)
	MarkNotificationRead(context.Context, int, int64) error
	MarkAllNotificationsRead(context.Context, int) error
}

type Repository interface {
	ShareRepository
	CommentRepository
	NotificationRepository
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }
func (s *Service) CreateShare(ctx context.Context, ownerID int, kind string, resourceID int64, ttlHours int) (*domain.Share, error) {
	if ownerID < 1 {
		return nil, domain.ErrInvalid
	}
	if err := domain.ValidateShareResource(kind, resourceID); err != nil {
		return nil, err
	}
	if err := domain.ValidateShareTTL(ttlHours); err != nil {
		return nil, err
	}
	token, err := domain.GenerateShareToken()
	if err != nil {
		return nil, err
	}
	var expires *time.Time
	if ttlHours > 0 {
		v := s.now().Add(time.Duration(ttlHours) * time.Hour)
		expires = &v
	}
	return s.repo.CreateShare(ctx, ownerID, kind, resourceID, token, expires)
}

func (s *Service) ListShares(ctx context.Context, ownerID, limit int, beforeID int64) ([]domain.Share, *int64, error) {
	if ownerID < 1 || beforeID < 0 {
		return nil, nil, domain.ErrInvalid
	}
	return s.repo.ListShares(ctx, ownerID, domain.NormalizePage(limit), beforeID)
}

func (s *Service) GetShare(ctx context.Context, token string) (*domain.ShareView, error) {
	if len(token) < 32 || len(token) > 128 {
		return nil, domain.ErrNotFound
	}
	return s.repo.GetShare(ctx, token)
}

func (s *Service) RevokeShare(ctx context.Context, ownerID int, id int64) error {
	if id < 1 {
		return domain.ErrInvalid
	}
	return s.repo.RevokeShare(ctx, ownerID, id)
}

func (s *Service) ListComments(ctx context.Context, pinID int64, limit int, before int64) ([]domain.Comment, *int64, int64, error) {
	if pinID < 1 || before < 0 {
		return nil, nil, 0, domain.ErrInvalid
	}
	return s.repo.ListComments(ctx, pinID, domain.NormalizePage(limit), before)
}

func (s *Service) CreateComment(ctx context.Context, userID int, pinID int64, body string, parentID *int64) (*domain.Comment, error) {
	body, err := domain.NormalizeComment(body)
	if err != nil {
		return nil, err
	}
	if userID < 1 || pinID < 1 || (parentID != nil && *parentID < 1) {
		return nil, domain.ErrInvalid
	}
	return s.repo.CreateComment(ctx, userID, pinID, body, parentID)
}

func (s *Service) UpdateComment(ctx context.Context, userID int, id int64, body string) (*domain.Comment, error) {
	body, err := domain.NormalizeComment(body)
	if err != nil {
		return nil, err
	}
	if userID < 1 || id < 1 {
		return nil, domain.ErrInvalid
	}
	return s.repo.UpdateComment(ctx, userID, id, body)
}

func (s *Service) DeleteComment(ctx context.Context, userID int, id int64) error {
	if userID < 1 || id < 1 {
		return domain.ErrInvalid
	}
	return s.repo.DeleteComment(ctx, userID, id)
}

func (s *Service) ListNotifications(ctx context.Context, userID, limit int, before int64) ([]domain.Notification, *int64, error) {
	if userID < 1 || before < 0 {
		return nil, nil, domain.ErrInvalid
	}
	return s.repo.ListNotifications(ctx, userID, domain.NormalizePage(limit), before)
}

func (s *Service) UnreadCount(ctx context.Context, userID int) (int64, error) {
	return s.repo.UnreadCount(ctx, userID)
}

func (s *Service) MarkNotificationRead(ctx context.Context, userID int, id int64) error {
	if userID < 1 || id < 1 {
		return domain.ErrInvalid
	}
	return s.repo.MarkNotificationRead(ctx, userID, id)
}

func (s *Service) MarkAllNotificationsRead(ctx context.Context, userID int) error {
	if userID < 1 {
		return domain.ErrInvalid
	}
	return s.repo.MarkAllNotificationsRead(ctx, userID)
}

func (s *Service) Event(ctx context.Context, uid int, id int64) (*domain.Notification, error) {
	if uid < 1 || id < 1 {
		return nil, domain.ErrInvalid
	}
	return s.repo.Event(ctx, uid, id)
}
