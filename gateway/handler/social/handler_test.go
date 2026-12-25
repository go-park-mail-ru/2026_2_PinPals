package social_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"2026_2_PinPals/gateway/handler"
	"2026_2_PinPals/gateway/handler/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/middleware"
	delivery "2026_2_PinPals/social_service/delivery/grpc"
	"2026_2_PinPals/social_service/domain"
	"2026_2_PinPals/social_service/usecase"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type stubRepository struct{ usecase.Repository }

func (stubRepository) GetShare(context.Context, string) (*domain.ShareView, error) {
	return nil, domain.ErrNotFound
}

func testHandler(t *testing.T) (*social.Handler, *middleware.TokenManager) {
	t.Helper()
	tm := middleware.NewTokenManager([]byte(strings.Repeat("s", 32)), 3600)
	l := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterSocialServiceServer(server, delivery.NewServer(usecase.NewService(stubRepository{}), tm))
	go func() { _ = server.Serve(l) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///social", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return social.NewHandler(pb.NewSocialServiceClient(conn), handler.RPC{Logger: slog.Default()}, "http://localhost"), tm
}

func TestPrivateCommentMutationRequiresAuthentication(t *testing.T) {
	h, _ := testHandler(t)
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/social/pins/4/comments", strings.NewReader(`{"body":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
	}
}

func TestCookieMutationRequiresCSRF(t *testing.T) {
	h, tm := testHandler(t)
	token, err := tm.Issue(7)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/social/pins/4/comments", strings.NewReader(`{"body":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: middleware.AccessTokenCookieName,
		Value: token})
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
	}
}

func TestShareLookupIsPublicAndUsesOpaqueToken(t *testing.T) {
	h, _ := testHandler(t)
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/social/shares/abcdefghijklmnopqrstuvwxyz123456", nil)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
	}
}
