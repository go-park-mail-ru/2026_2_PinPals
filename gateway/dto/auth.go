package dto

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields auth.go

import (
	"time"

	authv1 "2026_2_PinPals/gen/auth/v1"
)

type RegisterHTTPRequest struct {
	Name        string  `json:"name"`
	UserTag     string  `json:"user_tag"`
	BirthDate   string  `json:"birth_date"`
	Password    string  `json:"password"`
	Description *string `json:"description,omitempty"`
	AvatarURL   *string `json:"avatar_url,omitempty"`
}

type LoginHTTPRequest struct {
	UserTag  string `json:"user_tag"`
	Password string `json:"password"`
}

type authUserHTTP struct {
	ID          int       `json:"user_id"`
	Name        string    `json:"name"`
	UserTag     string    `json:"user_tag"`
	BirthDate   time.Time `json:"birth_date"`
	Description *string   `json:"description,omitempty"`
	AvatarURL   *string   `json:"avatar_url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func AuthUserToHTTP(value *authv1.AuthUser) authUserHTTP {
	return authUserHTTP{
		ID:          int(value.GetUserId()),
		Name:        value.GetName(),
		UserTag:     value.GetUserTag(),
		BirthDate:   dateToTime(value.GetBirthDate()),
		Description: CloneString(value.Description),
		AvatarURL:   CloneString(value.AvatarUrl),
		CreatedAt:   timestampToTime(value.GetCreatedAt()),
	}
}
