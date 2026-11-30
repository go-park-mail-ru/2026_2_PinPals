package http

import (
	"encoding/json"
	"strings"
	"testing"

	"2026_2_PinPals/pin_service/domain"
)

func TestPinAuthorResponseAlwaysIncludesFollowersCount(t *testing.T) {
	response := PinWithAuthorResponseFromDomain(domain.PinWithAuthor{
		Pin:    domain.Pin{ID: 1, CreatorID: 7, Name: "Pin"},
		Author: domain.Author{ID: 7, Name: "Author", UserTag: "author", FollowersCount: 0},
	}, "")
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"followers_count":0`) {
		t.Fatalf("followers_count must be present even when zero: %s", body)
	}
}
