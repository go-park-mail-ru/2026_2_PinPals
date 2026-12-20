package domain

import "time"

type User struct {
	ID             int
	Name           string
	UserTag        string
	FollowersCount int64
	IsSubscribed   bool
	BirthDate      time.Time
	Description    *string
	AvatarURL      *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time
}

type UpdateProfileInput struct {
	BirthDate      *time.Time
	Name           *string
	UserTag        *string
	Description    *string
	DescriptionSet bool
	AvatarURL      *string
	AvatarURLSet   bool
}
