package usecase

import (
	"context"
	"testing"
	"time"

	"2026_2_PinPals/social_service/domain"
)

type repositoryStub struct {
	Repository
	owner      int
	kind       string
	resourceID int64
	token      string
	expires    *time.Time
}

func (r *repositoryStub) CreateShare(_ context.Context, owner int, kind string, resourceID int64, token string, expires *time.Time) (*domain.Share, error) {
	r.owner, r.kind, r.resourceID, r.token, r.expires = owner, kind, resourceID, token, expires
	return &domain.Share{ID: 5, OwnerID: owner, ResourceType: kind, ResourceID: resourceID, Token: token, ExpiresAt: expires}, nil
}

func TestCreateShareSetsExpiryAndNeverReturnsPredictableToken(t *testing.T) {
	repo := &repositoryStub{}
	svc := NewService(repo)
	svc.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	share, err := svc.CreateShare(context.Background(), 9, "pin", 42, 24)
	if err != nil {
		t.Fatal(err)
	}
	if repo.owner != 9 || repo.kind != "pin" || repo.resourceID != 42 {
		t.Fatalf("unexpected repository call: %#v", repo)
	}
	if repo.expires == nil || !repo.expires.Equal(svc.now().Add(24*time.Hour)) {
		t.Fatalf("expiry=%v", repo.expires)
	}
	if len(share.Token) < 32 {
		t.Fatalf("token too short: %q", share.Token)
	}
}

func TestCreateShareRejectsInvalidResourceBeforeRepository(t *testing.T) {
	repo := &repositoryStub{}
	svc := NewService(repo)
	if _, err := svc.CreateShare(context.Background(), 1, "user", 2, 0); err == nil {
		t.Fatal("expected invalid resource")
	}
	if repo.token != "" {
		t.Fatal("repository must not be called for invalid input")
	}
}

func TestCreateShareZeroExpiryMeansNoExpiry(t *testing.T) {
	repo := &repositoryStub{}
	svc := NewService(repo)
	_, err := svc.CreateShare(context.Background(), 1, "desk", 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if repo.expires != nil {
		t.Fatalf("expires_at=%v, want nil", repo.expires)
	}
}
