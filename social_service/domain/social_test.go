package domain

import (
	"strings"
	"testing"
)

func TestValidateCommentRejectsBlankAndOversizedBody(t *testing.T) {
	if err := ValidateComment(" \n\t "); err == nil {
		t.Fatal("expected blank comment to be rejected")
	}
	if err := ValidateComment(strings.Repeat("я", MaxCommentRunes+1)); err == nil {
		t.Fatal("expected oversized comment to be rejected")
	}
}

func TestValidateCommentAcceptsUnicodeWithinLimit(t *testing.T) {
	if err := ValidateComment(" Привет, мир! "); err != nil {
		t.Fatalf("expected valid comment, got %v", err)
	}
}

func TestValidateShareResource(t *testing.T) {
	for _, tc := range []struct {
		kind string
		id   int64
		want bool
	}{
		{kind: "pin", id: 12, want: true}, {kind: "desk", id: 3, want: true},
		{kind: "user", id: 12, want: false}, {kind: "pin", id: 0, want: false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			if got := ValidateShareResource(tc.kind, tc.id) == nil; got != tc.want {
				t.Fatalf("valid=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizePage(t *testing.T) {
	if got := NormalizePage(0); got != DefaultPageSize {
		t.Fatalf("default page size = %d, want %d", got, DefaultPageSize)
	}
	if got := NormalizePage(MaxPageSize + 1); got != MaxPageSize {
		t.Fatalf("max page size = %d, want %d", got, MaxPageSize)
	}
	if got := NormalizePage(17); got != 17 {
		t.Fatalf("page size = %d, want 17", got)
	}
}

func TestGenerateShareTokenIsOpaqueAndUnique(t *testing.T) {
	first, err := GenerateShareToken()
	if err != nil {
		t.Fatalf("GenerateShareToken() error = %v", err)
	}
	second, err := GenerateShareToken()
	if err != nil {
		t.Fatalf("GenerateShareToken() second error = %v", err)
	}
	if len(first) < 32 || first == second {
		t.Fatalf("tokens must be unique and at least 32 chars: %q, %q", first, second)
	}
}

func TestValidateShareTTL(t *testing.T) {
	for _, value := range []int{0, 1, MaxShareTTLHours} {
		if err := ValidateShareTTL(value); err != nil {
			t.Fatalf("TTL %d rejected: %v", value, err)
		}
	}
	for _, value := range []int{-1, MaxShareTTLHours + 1} {
		if err := ValidateShareTTL(value); err == nil {
			t.Fatalf("TTL %d accepted", value)
		}
	}
}
