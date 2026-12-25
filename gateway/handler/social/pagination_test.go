package social

import (
	"net/http/httptest"
	"testing"
)

func TestPaginationParamsRejectsMalformedAndOutOfRangeValues(t *testing.T) {
	for _, target := range []string{"/comments?limit=abc", "/comments?limit=101", "/comments?before_id=0", "/comments?before_id=not-a-number"} {
		t.Run(target, func(t *testing.T) {
			req := httptest.NewRequest("GET", target, nil)
			res := httptest.NewRecorder()
			if _, _, ok := paginationParams(res, req); ok {
				t.Fatal("expected invalid pagination")
			}
			if res.Code != 400 {
				t.Fatalf("status=%d, want 400", res.Code)
			}
		})
	}
}

func TestPaginationParamsAllowsDefaultsAndKeysetCursor(t *testing.T) {
	req := httptest.NewRequest("GET", "/comments?limit=20&before_id=42", nil)
	res := httptest.NewRecorder()
	limit, before, ok := paginationParams(res, req)
	if !ok || limit != 20 || before != 42 {
		t.Fatalf("got %d %d %v", limit, before, ok)
	}
}
