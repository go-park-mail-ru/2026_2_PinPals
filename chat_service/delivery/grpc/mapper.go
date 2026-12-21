package grpc

import (
	"2026_2_PinPals/chat_service/domain"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	"2026_2_PinPals/pkg/images"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Server) toProtoChat(chat domain.Chat) *chatv1.ChatResponse {
	participant := &chatv1.ParticipantResponse{
		UserId:  int32(chat.Participant.ID),
		Name:    chat.Participant.Name,
		UserTag: chat.Participant.UserTag,
	}
	if chat.Participant.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *chat.Participant.AvatarURL)
		participant.AvatarUrl = &avatarURL
	}
	response := &chatv1.ChatResponse{
		ChatId: int32(chat.ID), UnreadCount: chat.UnreadCount, LastReadMessageId: int32(chat.LastReadMessageID),
		Name:        chat.Name,
		Participant: participant,
		CreatedAt:   timestamppb.New(chat.CreatedAt),
		UpdatedAt:   timestamppb.New(chat.UpdatedAt),
	}
	if chat.LastMessage != nil {
		response.LastMessage = toProtoMessage(*chat.LastMessage)
	}
	return response
}

func toProtoMessage(message domain.MessageView) *chatv1.MessageResponse {
	response := &chatv1.MessageResponse{
		MessageId:  int32(message.ID),
		ChatId:     int32(message.ChatID),
		AuthorId:   int32(message.AuthorID),
		AuthorName: message.AuthorName,
		AuthorTag:  message.AuthorTag,
		Body:       message.Body,
		CreatedAt:  timestamppb.New(message.CreatedAt),
	}
	if message.RelatedTo != nil {
		relatedTo := int32(*message.RelatedTo)
		response.RelatedTo = &relatedTo
	}
	if message.DeletedAt != nil {
		response.DeletedAt = timestamppb.New(*message.DeletedAt)
	}
	return response
}

func toProtoMessageEvent(message domain.MessageView) *chatv1.ChatServerFrame {
	return &chatv1.ChatServerFrame{
		Event: &chatv1.ChatServerFrame_Message{Message: &chatv1.ChatMessageEvent{Message: toProtoMessage(message)}},
	}
}

func toProtoDeletedEvent(chatID, messageID int) *chatv1.ChatServerFrame {
	return &chatv1.ChatServerFrame{
		Event: &chatv1.ChatServerFrame_MessageDeleted{MessageDeleted: &chatv1.ChatMessageDeletedEvent{
			ChatId:    int32(chatID),
			MessageId: int32(messageID),
		}},
	}
}

func toProtoChatList(chats []domain.Chat, mapChat func(domain.Chat) *chatv1.ChatResponse) *chatv1.ListChatsResponse {
	response := &chatv1.ListChatsResponse{Items: make([]*chatv1.ChatResponse, 0, len(chats))}
	for _, chat := range chats {
		response.Items = append(response.Items, mapChat(chat))
	}
	return response
}

func toProtoMessageList(messages []domain.MessageView) *chatv1.ListMessagesResponse {
	response := &chatv1.ListMessagesResponse{Items: make([]*chatv1.MessageResponse, 0, len(messages))}
	for _, message := range messages {
		response.Items = append(response.Items, toProtoMessage(message))
	}
	return response
}
