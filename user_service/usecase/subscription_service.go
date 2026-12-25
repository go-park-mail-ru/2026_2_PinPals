package usecase

import (
	"context"

	"2026_2_PinPals/user_service/domain"
)

type SubscriptionRepository interface {
	ListSubscriptions(ctx context.Context, subscriberID, limit, offset int) ([]domain.User, error)
	CreateSubscription(ctx context.Context, subscriberID int, subscribeeID int) error
	DeleteSubscription(ctx context.Context, subscriberID int, subscribeeID int) error
}

type SubscriptionService struct{ repository SubscriptionRepository }

func NewSubscriptionService(repository SubscriptionRepository) *SubscriptionService {
	return &SubscriptionService{repository: repository}
}

func (s *SubscriptionService) Subscribe(ctx context.Context, subscriberID, subscribeeID int) error {
	if subscriberID < 1 || subscribeeID < 1 || subscriberID == subscribeeID {
		return domain.ErrValidation
	}
	return s.repository.CreateSubscription(ctx, subscriberID, subscribeeID)
}

func (s *SubscriptionService) Unsubscribe(ctx context.Context, subscriberID, subscribeeID int) error {
	if subscriberID < 1 || subscribeeID < 1 {
		return domain.ErrValidation
	}
	return s.repository.DeleteSubscription(ctx, subscriberID, subscribeeID)
}

func (s *SubscriptionService) ListSubscriptions(ctx context.Context, subscriberID, limit, offset int) ([]domain.User, error) {
	if subscriberID < 1 || limit < 1 || limit > 100 || offset < 0 {
		return nil, domain.ErrValidation
	}
	return s.repository.ListSubscriptions(ctx, subscriberID, limit, offset)
}
