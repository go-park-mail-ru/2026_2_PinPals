package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpmocks "2026_2_PinPals/pin_service/delivery/http/mocks"
	"2026_2_PinPals/pin_service/domain"
	"2026_2_PinPals/pkg/middleware"
	"go.uber.org/mock/gomock"
)

func TestSearchDesksPassesOptionalVisitorID(t *testing.T) {
	t.Run("authenticated visitor", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		service := httpmocks.NewMockSearchService(ctrl)
		service.EXPECT().SearchDesks(gomock.Any(), "art", 20, 0, 42).
			Return([]domain.Desk{{ID: 1, CreatorID: 7, Name: "Art", EntryStatus: domain.EntryStatusSubscribers}}, nil)
		handler := NewSearchHandler(service, "")
		manager := middleware.NewTokenManager([]byte("01234567890123456789012345678901"), 3600)
		token, err := manager.Issue(42)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/desks/search?q=art", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		middleware.OptionalAccess(manager)(http.HandlerFunc(handler.SearchDesks)).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entry_status":1`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("anonymous visitor", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		service := httpmocks.NewMockSearchService(ctrl)
		service.EXPECT().SearchDesks(gomock.Any(), "art", 20, 0, 0).
			Return([]domain.Desk{}, nil)
		handler := NewSearchHandler(service, "")
		req := httptest.NewRequest(http.MethodGet, "/api/v1/desks/search?q=art", nil)
		rec := httptest.NewRecorder()
		manager := middleware.NewTokenManager([]byte("01234567890123456789012345678901"), 3600)
		middleware.OptionalAccess(manager)(http.HandlerFunc(handler.SearchDesks)).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}
