package dto

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields pin.go

import (
	"encoding/json"
	"time"

	pinv1 "2026_2_PinPals/gen/pin/v1"
)

type ListPinsHTTPRequest struct {
	Limit  *int `json:"limit,omitempty"`
	Cursor *struct {
		CreatedAt time.Time `json:"created_at"`
		ID        int       `json:"id"`
	} `json:"cursor,omitempty"`
}

// An explicit JSON null clears fields, while omitted fields preserve them.
//
//easyjson:skip
type UpdatePinHTTPRequest struct {
	Name             *string         `json:"name,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
}

type authorHTTP struct {
	ID             int     `json:"user_id"`
	Name           string  `json:"name"`
	UserTag        string  `json:"user_tag"`
	AvatarURL      *string `json:"avatar_url,omitempty"`
	FollowersCount int64   `json:"followers_count"`
	IsSubscribed   bool    `json:"is_subscribed"`
}

type pinHTTP struct {
	ID          int         `json:"pin_id"`
	CreatorID   int         `json:"creator_id"`
	ImageURL    string      `json:"image_url"`
	Name        string      `json:"name"`
	Description *string     `json:"description,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	Author      *authorHTTP `json:"author,omitempty"`
}

type cursorHTTP struct {
	CreatedAt time.Time `json:"created_at"`
	ID        int       `json:"id"`
}

type pinListHTTP struct {
	Pins       []pinHTTP   `json:"pins"`
	NextCursor *cursorHTTP `json:"next_cursor,omitempty"`
}

type pinSearchHTTP struct {
	Pins []pinHTTP `json:"pins"`
}

type likeStatsHTTP struct {
	Count     int64 `json:"likes_count"`
	LikedByMe bool  `json:"liked_by_me"`
}

func PinToHTTP(value *pinv1.PinResponse) pinHTTP {
	result := pinHTTP{
		ID:          int(value.GetPinId()),
		CreatorID:   int(value.GetCreatorId()),
		ImageURL:    value.GetImageUrl(),
		Name:        value.GetName(),
		Description: CloneString(value.Description),
		CreatedAt:   timestampToTime(value.GetCreatedAt()),
	}
	if value.GetAuthor() != nil {
		result.Author = &authorHTTP{
			ID:             int(value.GetAuthor().GetUserId()),
			Name:           value.GetAuthor().GetName(),
			UserTag:        value.GetAuthor().GetUserTag(),
			AvatarURL:      CloneString(value.GetAuthor().AvatarUrl),
			FollowersCount: value.GetAuthor().GetFollowersCount(),
			IsSubscribed:   value.GetAuthor().GetIsSubscribed(),
		}
	}
	return result
}

func PinListToHTTP(value *pinv1.PinListResponse) pinListHTTP {
	result := pinListHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, PinToHTTP(pin))
	}
	if value.GetNextCursor() != nil {
		result.NextCursor = &cursorHTTP{
			CreatedAt: timestampToTime(value.GetNextCursor().GetCreatedAt()),
			ID:        int(value.GetNextCursor().GetId()),
		}
	}
	return result
}

func PinSearchToHTTP(value *pinv1.SearchPinsResponse) pinSearchHTTP {
	result := pinSearchHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, PinToHTTP(pin))
	}
	return result
}

func LikeStatsToHTTP(value *pinv1.LikeStatsResponse) likeStatsHTTP {
	return likeStatsHTTP{Count: value.GetLikesCount(), LikedByMe: value.GetLikedByMe()}
}
