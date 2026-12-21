package dto

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields chat.go

import (
	"time"

	chatv1 "2026_2_PinPals/gen/chat/v1"
)

type CreateChatHTTPRequest struct {
	UserID int `json:"user_id"`
}

type SendMessageHTTPRequest struct {
	Body      string `json:"body"`
	RelatedTo *int   `json:"related_to,omitempty"`
}

type participantHTTP struct {
	ID        int     `json:"user_id"`
	Name      string  `json:"name"`
	UserTag   string  `json:"user_tag"`
	AvatarURL *string `json:"avatar_url,omitempty"`
}

type ChatHTTP struct {
	UnreadCount       int64           `json:"unread_count"`
	LastReadMessageID int32           `json:"last_read_message_id"`
	ID                int             `json:"chat_id"`
	Name              string          `json:"name"`
	Participant       participantHTTP `json:"participant"`
	LastMessage       *MessageHTTP    `json:"last_message,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type MessageHTTP struct {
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

func ChatToHTTP(value *chatv1.ChatResponse) ChatHTTP {
	result := ChatHTTP{UnreadCount: value.UnreadCount, LastReadMessageID: value.LastReadMessageId,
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
			AvatarURL: CloneString(value.GetParticipant().AvatarUrl),
		}
	}
	if value.GetLastMessage() != nil {
		converted := MessageToHTTP(value.GetLastMessage())
		result.LastMessage = &converted
	}
	return result
}

func MessageToHTTP(value *chatv1.MessageResponse) MessageHTTP {
	result := MessageHTTP{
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

type ReadChatRequest struct {
	LastReadMessageID *int32 `json:"last_read_message_id,omitempty"`
}
