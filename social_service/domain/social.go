package domain

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxCommentRunes  = 2000
	DefaultPageSize  = 20
	MaxPageSize      = 100
	MaxShareTTLHours = 24 * 365
)

var (
	ErrInvalid        = errors.New("invalid social resource")
	ErrNotFound       = errors.New("social resource not found")
	ErrForbidden      = errors.New("social resource forbidden")
	ErrConflict       = errors.New("social resource conflict")
	ErrInvalidComment = errors.New("comment must contain 1-2000 characters")
	ErrInvalidShare   = errors.New("share must reference an existing pin or desk")
)

type Share struct {
	ID           int64
	OwnerID      int
	ResourceType string
	ResourceID   int64
	Token        string
	CreatedAt    time.Time
	ExpiresAt    *time.Time
	RevokedAt    *time.Time
}

type ShareView struct {
	ShareID      int64
	ResourceType string
	ResourceID   int64
	Title        string
	Description  *string
	ImageURL     *string
	OwnerID      int
	OwnerName    string
	OwnerTag     string
	CreatedAt    time.Time
}

type Comment struct {
	ParentID        *int64
	AuthorAvatarURL *string
	ID              int64
	PinID           int64
	AuthorID        int
	AuthorName      string
	AuthorTag       string
	Body            string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Notification struct {
	ActorAvatarURL *string
	ID             int64
	Type           string
	ResourceType   *string
	ResourceID     *int64
	CommentID      *int64
	ActorID        *int
	ActorName      *string
	ActorTag       *string
	CreatedAt      time.Time
	ReadAt         *time.Time
}

func ValidateComment(body string) error {
	body = strings.TrimSpace(body)
	if body == "" || !utf8.ValidString(body) || strings.ContainsRune(body, 0) || utf8.RuneCountInString(body) > MaxCommentRunes {
		return ErrInvalidComment
	}
	return nil
}

func NormalizeComment(body string) (string, error) {
	body = strings.TrimSpace(body)
	if err := ValidateComment(body); err != nil {
		return "", err
	}
	return body, nil
}

func ValidateShareResource(resourceType string, resourceID int64) error {
	if (resourceType != "pin" && resourceType != "desk") || resourceID < 1 || resourceID > math.MaxInt32 {
		return ErrInvalidShare
	}
	return nil
}

func NormalizePage(limit int) int {
	if limit < 1 {
		return DefaultPageSize
	}
	if limit > MaxPageSize {
		return MaxPageSize
	}
	return limit
}

func ValidateShareTTL(hours int) error {
	if hours < 0 || hours > MaxShareTTLHours {
		return ErrInvalid
	}
	return nil
}

func GenerateShareToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
