package grpc

import (
	"2026_2_PinPals/auth_service/domain"
	authv1 "2026_2_PinPals/gen/auth/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/images"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Server) toProtoAuthUser(user domain.User) *authv1.AuthUser {
	avatarURL := user.AvatarURL
	if avatarURL != nil {
		publicURL := images.PublicURL(s.baseURL, *avatarURL)
		avatarURL = &publicURL
	}

	response := &authv1.AuthUser{
		UserId:    int32(user.ID),
		Name:      user.Name,
		UserTag:   user.UserTag,
		BirthDate: grpcapi.DateFromTime(user.BirthDate),
		CreatedAt: timestamppb.New(user.CreatedAt),
	}
	if user.Description != nil {
		response.Description = user.Description
	}
	if avatarURL != nil {
		response.AvatarUrl = avatarURL
	}
	return response
}

func optionalString(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}
