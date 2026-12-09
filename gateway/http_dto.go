package gateway

import (
	"time"

	authv1 "2026_2_PinPals/gen/auth/v1"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	pinv1 "2026_2_PinPals/gen/pin/v1"
	userv1 "2026_2_PinPals/gen/user/v1"

	"google.golang.org/protobuf/types/known/timestamppb"
)

type authUserHTTP struct {
	ID          int       `json:"user_id"`
	Name        string    `json:"name"`
	UserTag     string    `json:"user_tag"`
	BirthDate   time.Time `json:"birth_date"`
	Description *string   `json:"description,omitempty"`
	AvatarURL   *string   `json:"avatar_url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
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

type deskHTTP struct {
	ID           int       `json:"desk_id"`
	CreatorID    int       `json:"creator_id"`
	Name         string    `json:"name"`
	Description  *string   `json:"description,omitempty"`
	AvatarImgURL *string   `json:"avatar_img_url,omitempty"`
	EntryStatus  int16     `json:"entry_status"`
	CreatedAt    time.Time `json:"created_at"`
	Pins         []pinHTTP `json:"pins,omitempty"`
}

type deskListHTTP struct {
	Desks []deskHTTP `json:"desks"`
}

type deskPreviewHTTP struct {
	Pins []pinHTTP `json:"pins"`
}

type likeStatsHTTP struct {
	Count     int64 `json:"likes_count"`
	LikedByMe bool  `json:"liked_by_me"`
}

type participantHTTP struct {
	ID        int     `json:"user_id"`
	Name      string  `json:"name"`
	UserTag   string  `json:"user_tag"`
	AvatarURL *string `json:"avatar_url,omitempty"`
}

type chatHTTP struct {
	ID          int             `json:"chat_id"`
	Name        string          `json:"name"`
	Participant participantHTTP `json:"participant"`
	LastMessage *messageHTTP    `json:"last_message,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type messageHTTP struct {
	ID         int        `json:"message_id"`
	ChatID     int        `json:"chat_id"`
	AuthorID   int        `json:"author_id"`
	AuthorName string     `json:"author_name"`
	AuthorTag  string     `json:"author_tag"`
	Body       string     `json:"body"`
	RelatedTo  *int       `json:"related_to,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
}

func authUserToHTTP(value *authv1.AuthUser) authUserHTTP {
	return authUserHTTP{
		ID:          int(value.GetUserId()),
		Name:        value.GetName(),
		UserTag:     value.GetUserTag(),
		BirthDate:   dateToTime(value.GetBirthDate()),
		Description: cloneString(value.Description),
		AvatarURL:   cloneString(value.AvatarUrl),
		CreatedAt:   timestampToTime(value.GetCreatedAt()),
	}
}

func userProfileToHTTP(value *userv1.UserProfileResponse) userProfileHTTP {
	return userProfileHTTP{
		ID:             int(value.GetUserId()),
		Name:           value.GetName(),
		UserTag:        value.GetUserTag(),
		BirthDate:      dateToTime(value.GetBirthDate()),
		Description:    cloneString(value.Description),
		AvatarURL:      cloneString(value.AvatarUrl),
		CreatedAt:      timestampToTime(value.GetCreatedAt()),
		FollowersCount: value.GetFollowersCount(),
	}
}

func publicUserToHTTP(value *userv1.PublicUserResponse) publicUserHTTP {
	return publicUserHTTP{
		ID:             int(value.GetUserId()),
		Name:           value.GetName(),
		UserTag:        value.GetUserTag(),
		Description:    cloneString(value.Description),
		AvatarURL:      cloneString(value.AvatarUrl),
		CreatedAt:      timestampToTime(value.GetCreatedAt()),
		FollowersCount: value.GetFollowersCount(),
		IsSubscribed:   value.GetIsSubscribed(),
	}
}

func userSearchToHTTP(value *userv1.SearchUsersResponse) map[string]any {
	items := make([]userSearchItemHTTP, 0, len(value.GetUsers()))
	for _, user := range value.GetUsers() {
		items = append(items, userSearchItemHTTP{
			ID:          int(user.GetUserId()),
			Name:        user.GetName(),
			UserTag:     user.GetUserTag(),
			Description: cloneString(user.Description),
			AvatarURL:   cloneString(user.AvatarUrl),
		})
	}
	return map[string]any{"users": items}
}

func pinToHTTP(value *pinv1.PinResponse) pinHTTP {
	result := pinHTTP{
		ID:          int(value.GetPinId()),
		CreatorID:   int(value.GetCreatorId()),
		ImageURL:    value.GetImageUrl(),
		Name:        value.GetName(),
		Description: cloneString(value.Description),
		CreatedAt:   timestampToTime(value.GetCreatedAt()),
	}
	if value.GetAuthor() != nil {
		result.Author = &authorHTTP{
			ID:             int(value.GetAuthor().GetUserId()),
			Name:           value.GetAuthor().GetName(),
			UserTag:        value.GetAuthor().GetUserTag(),
			AvatarURL:      cloneString(value.GetAuthor().AvatarUrl),
			FollowersCount: value.GetAuthor().GetFollowersCount(),
			IsSubscribed:   value.GetAuthor().GetIsSubscribed(),
		}
	}
	return result
}

func pinListToHTTP(value *pinv1.PinListResponse) pinListHTTP {
	result := pinListHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, pinToHTTP(pin))
	}
	if value.GetNextCursor() != nil {
		result.NextCursor = &cursorHTTP{
			CreatedAt: timestampToTime(value.GetNextCursor().GetCreatedAt()),
			ID:        int(value.GetNextCursor().GetId()),
		}
	}
	return result
}

func pinSearchToHTTP(value *pinv1.SearchPinsResponse) pinSearchHTTP {
	result := pinSearchHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, pinToHTTP(pin))
	}
	return result
}

func deskToHTTP(value *pinv1.DeskResponse) deskHTTP {
	result := deskHTTP{
		ID:           int(value.GetDeskId()),
		CreatorID:    int(value.GetCreatorId()),
		Name:         value.GetName(),
		Description:  cloneString(value.Description),
		AvatarImgURL: cloneString(value.AvatarImgUrl),
		EntryStatus:  int16(value.GetEntryStatus()),
		CreatedAt:    timestampToTime(value.GetCreatedAt()),
	}
	if value.Pins != nil {
		result.Pins = make([]pinHTTP, 0, len(value.GetPins()))
		for _, pin := range value.GetPins() {
			result.Pins = append(result.Pins, pinToHTTP(pin))
		}
	}
	return result
}

func deskListToHTTP(value *pinv1.DeskListResponse) deskListHTTP {
	result := deskListHTTP{Desks: make([]deskHTTP, 0, len(value.GetDesks()))}
	for _, desk := range value.GetDesks() {
		result.Desks = append(result.Desks, deskToHTTP(desk))
	}
	return result
}

func deskPreviewToHTTP(value *pinv1.DeskPreviewResponse) deskPreviewHTTP {
	result := deskPreviewHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, pinToHTTP(pin))
	}
	return result
}

func likeStatsToHTTP(value *pinv1.LikeStatsResponse) likeStatsHTTP {
	return likeStatsHTTP{Count: value.GetLikesCount(), LikedByMe: value.GetLikedByMe()}
}

func chatToHTTP(value *chatv1.ChatResponse) chatHTTP {
	result := chatHTTP{
		ID:        int(value.GetChatId()),
		Name:      value.GetName(),
		CreatedAt: timestampToTime(value.GetCreatedAt()),
		UpdatedAt: timestampToTime(value.GetUpdatedAt()),
	}
	if value.GetParticipant() != nil {
		result.Participant = participantHTTP{
			ID:        int(value.GetParticipant().GetUserId()),
			Name:      value.GetParticipant().GetName(),
			UserTag:   value.GetParticipant().GetUserTag(),
			AvatarURL: cloneString(value.GetParticipant().AvatarUrl),
		}
	}
	if value.GetLastMessage() != nil {
		converted := messageToHTTP(value.GetLastMessage())
		result.LastMessage = &converted
	}
	return result
}

func messageToHTTP(value *chatv1.MessageResponse) messageHTTP {
	result := messageHTTP{
		ID:         int(value.GetMessageId()),
		ChatID:     int(value.GetChatId()),
		AuthorID:   int(value.GetAuthorId()),
		AuthorName: value.GetAuthorName(),
		AuthorTag:  value.GetAuthorTag(),
		Body:       value.GetBody(),
		CreatedAt:  timestampToTime(value.GetCreatedAt()),
	}
	if value.RelatedTo != nil {
		relatedTo := int(value.GetRelatedTo())
		result.RelatedTo = &relatedTo
	}
	if value.GetDeletedAt() != nil {
		deletedAt := timestampToTime(value.GetDeletedAt())
		result.DeletedAt = &deletedAt
	}
	return result
}

func timestampToTime(value *timestamppb.Timestamp) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.AsTime()
}

func dateToTime(value interface {
	GetYear() int32
	GetMonth() int32
	GetDay() int32
}) time.Time {
	if value == nil || value.GetYear() < 1 || value.GetMonth() < 1 || value.GetDay() < 1 {
		return time.Time{}
	}
	return time.Date(int(value.GetYear()), time.Month(value.GetMonth()), int(value.GetDay()), 0, 0, 0, 0, time.UTC)
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}
