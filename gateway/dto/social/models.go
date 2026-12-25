// Package dto contains browser-facing payloads serialized with easyjson.
package dto

import "time"

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields models.go

type CreateShareRequest struct {
	ResourceType   string `json:"resource_type"`
	ResourceID     int64  `json:"resource_id"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

type ShareResponse struct {
	ID           int64      `json:"id"`
	URL          string     `json:"url,omitempty"`
	ResourceType string     `json:"resource_type"`
	ResourceID   int64      `json:"resource_id"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
}

type ShareViewResponse struct {
	ShareID      int64     `json:"share_id"`
	ResourceType string    `json:"resource_type"`
	ResourceID   int64     `json:"resource_id"`
	Title        string    `json:"title"`
	Description  *string   `json:"description,omitempty"`
	ImageURL     *string   `json:"image_url,omitempty"`
	OwnerID      int       `json:"owner_id"`
	OwnerName    string    `json:"owner_name"`
	OwnerTag     string    `json:"owner_tag"`
	CreatedAt    time.Time `json:"created_at"`
}

type ShareListResponse struct {
	Items        []ShareResponse `json:"items"`
	NextBeforeID *int64          `json:"next_before_id,omitempty"`
}

type CommentRequest struct {
	ParentID *int64 `json:"parent_id,omitempty"`
	Body     string `json:"body"`
}

type CommentResponse struct {
	AuthorAvatarURL *string   `json:"author_avatar_url"`
	ParentID        *int64    `json:"parent_id,omitempty"`
	ID              int64     `json:"id"`
	PinID           int64     `json:"pin_id"`
	AuthorID        int       `json:"author_id"`
	AuthorName      string    `json:"author_name"`
	AuthorTag       string    `json:"author_tag"`
	Body            string    `json:"body"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type NotificationResponse struct {
	ActorAvatarURL *string    `json:"actor_avatar_url"`
	ID             int64      `json:"id"`
	Type           string     `json:"type"`
	ResourceType   *string    `json:"resource_type,omitempty"`
	ResourceID     *int64     `json:"resource_id,omitempty"`
	CommentID      *int64     `json:"comment_id,omitempty"`
	ActorID        *int       `json:"actor_id,omitempty"`
	ActorName      *string    `json:"actor_name,omitempty"`
	ActorTag       *string    `json:"actor_tag,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	ReadAt         *time.Time `json:"read_at,omitempty"`
}

type UnreadCountResponse struct {
	Count int64 `json:"count"`
}

type CommentListResponse struct {
	TotalCount   int64             `json:"total_count"`
	Items        []CommentResponse `json:"items"`
	NextBeforeID *int64            `json:"next_before_id,omitempty"`
}

type NotificationListResponse struct {
	Items        []NotificationResponse `json:"items"`
	NextBeforeID *int64                 `json:"next_before_id,omitempty"`
}

type NotificationEvent struct {
	Type         string               `json:"type"`
	Notification NotificationResponse `json:"notification"`
}
