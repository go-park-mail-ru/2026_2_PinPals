package dto

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields user.go

import (
	"encoding/json"
	"time"

	userv1 "2026_2_PinPals/gen/user/v1"
)

// An explicit JSON null clears fields, while omitted fields preserve them.
//
//easyjson:skip
type UserUpdateHTTPRequest struct {
	BirthDate        json.RawMessage `json:"birth_date,omitempty"`
	Name             *string         `json:"name,omitempty"`
	UserTag          *string         `json:"user_tag,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
	RemoveAvatar     bool            `json:"remove_avatar,omitempty"`
	FileData         string          `json:"file_data,omitempty"`
}

type userProfileHTTP struct {
	ID             int       `json:"user_id"`
	Name           string    `json:"name"`
	UserTag        string    `json:"user_tag"`
	BirthDate      time.Time `json:"birth_date"`
	Description    *string   `json:"description,omitempty"`
	AvatarURL      *string   `json:"avatar_url,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	FollowersCount int64     `json:"followers_count"`
}

type publicUserHTTP struct {
	ID             int       `json:"user_id"`
	Name           string    `json:"name"`
	UserTag        string    `json:"user_tag"`
	Description    *string   `json:"description,omitempty"`
	AvatarURL      *string   `json:"avatar_url,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	FollowersCount int64     `json:"followers_count"`
	IsSubscribed   bool      `json:"is_subscribed"`
}

type userSearchItemHTTP struct {
	ID          int     `json:"user_id"`
	Name        string  `json:"name"`
	UserTag     string  `json:"user_tag"`
	Description *string `json:"description,omitempty"`
	AvatarURL   *string `json:"avatar_url,omitempty"`
}

func UserProfileToHTTP(value *userv1.UserProfileResponse) userProfileHTTP {
	return userProfileHTTP{
		ID:             int(value.GetUserId()),
		Name:           value.GetName(),
		UserTag:        value.GetUserTag(),
		BirthDate:      dateToTime(value.GetBirthDate()),
		Description:    CloneString(value.Description),
		AvatarURL:      CloneString(value.AvatarUrl),
		CreatedAt:      timestampToTime(value.GetCreatedAt()),
		FollowersCount: value.GetFollowersCount(),
	}
}

func PublicUserToHTTP(value *userv1.PublicUserResponse) publicUserHTTP {
	return publicUserHTTP{
		ID:             int(value.GetUserId()),
		Name:           value.GetName(),
		UserTag:        value.GetUserTag(),
		Description:    CloneString(value.Description),
		AvatarURL:      CloneString(value.AvatarUrl),
		CreatedAt:      timestampToTime(value.GetCreatedAt()),
		FollowersCount: value.GetFollowersCount(),
		IsSubscribed:   value.GetIsSubscribed(),
	}
}

func UserSearchToHTTP(value *userv1.SearchUsersResponse) map[string]any {
	items := make([]userSearchItemHTTP, 0, len(value.GetUsers()))
	for _, user := range value.GetUsers() {
		items = append(items, userSearchItemHTTP{
			ID:          int(user.GetUserId()),
			Name:        user.GetName(),
			UserTag:     user.GetUserTag(),
			Description: CloneString(user.Description),
			AvatarURL:   CloneString(user.AvatarUrl),
		})
	}
	return map[string]any{"users": items}
}

type SubscriptionItem struct {
	UserID    int32   `json:"user_id"`
	UserTag   string  `json:"user_tag"`
	AvatarURL *string `json:"avatar_url"`
}

type SubscriptionList struct {
	Users []SubscriptionItem `json:"users"`
}
