package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"

	dto "2026_2_PinPals/gateway/dto/social"

	"github.com/mailru/easyjson"
)

func TestEasyJSONDTOEncodingRoundTrip(t *testing.T) {
	original := &dto.CommentRequest{Body: "hello world"}
	encoded, err := easyjson.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded dto.CommentRequest
	if err := easyjson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Body != original.Body {
		t.Fatalf("body=%q want %q", decoded.Body, original.Body)
	}
}

func TestDecodeJSONRejectsUnknownFieldForEasyJSONDTO(t *testing.T) {
	for _, json := range []string{
		`{"body":"hello","admin":true}`,
		`{"body":"hello","admin":null}`,
		`{"body":"hello"} {}`,
	} {
		t.Run(json, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/", strings.NewReader(json))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			var dst dto.CommentRequest
			if err := DecodeJSON(res, req, &dst); err == nil || res.Code != 400 {
				t.Fatalf("status=%d error=%v", res.Code, err)
			}
		})
	}
}
