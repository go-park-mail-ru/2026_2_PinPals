package grpc

import (
	"strings"
	"unicode/utf8"

	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/user_service/domain"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Server) toUpdateInput(request *userv1.UpdateMeRequest) (domain.UpdateProfileInput, error) {
	input := domain.UpdateProfileInput{}

	if request.Name != nil {
		value := strings.TrimSpace(request.GetName())
		if value == "" || utf8.RuneCountInString(value) > 255 {
			return input, domain.ErrValidation
		}
		input.Name = &value
	}
	if request.UserTag != nil {
		value := strings.TrimSpace(request.GetUserTag())
		if value == "" || utf8.RuneCountInString(value) > 64 {
			return input, domain.ErrValidation
		}
		input.UserTag = &value
	}
	if request.ClearDescription && request.Description != nil {
		return input, domain.ErrValidation
	}
	if request.ClearDescription {
		input.DescriptionSet = true
	} else if request.Description != nil {
		value := strings.TrimSpace(request.GetDescription())
		if value == "" || utf8.RuneCountInString(value) > 5000 {
			return input, domain.ErrValidation
		}
		input.DescriptionSet = true
		input.Description = &value
	}
	if request.RemoveAvatar && len(request.GetAvatarData()) > 0 {
		return input, domain.ErrValidation
	}
	if request.RemoveAvatar {
		input.AvatarURLSet = true
	}
	if request.BirthDate != nil {
		v, err := grpcapi.TimeFromDate(request.BirthDate)
		if err != nil {
			return input, domain.ErrValidation
		}
		input.BirthDate = &v
	}
	if input.BirthDate == nil && input.Name == nil && input.UserTag == nil && !input.DescriptionSet && !input.AvatarURLSet && len(request.GetAvatarData()) == 0 {
		return input, domain.ErrValidation
	}
	return input, nil
}

func (s *Server) toProtoUserProfile(user domain.User) *userv1.UserProfileResponse {
	response := &userv1.UserProfileResponse{
		UserId:         int32(user.ID),
		Name:           user.Name,
		UserTag:        user.UserTag,
		BirthDate:      grpcapi.DateFromTime(user.BirthDate),
		CreatedAt:      timestamppb.New(user.CreatedAt),
		FollowersCount: user.FollowersCount,
	}
	if user.Description != nil {
		description := *user.Description
		response.Description = &description
	}
	if user.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
		response.AvatarUrl = &avatarURL
	}
	return response
}

func (s *Server) toProtoPublicUser(user domain.User) *userv1.PublicUserResponse {
	response := &userv1.PublicUserResponse{
		UserId:         int32(user.ID),
		Name:           user.Name,
		UserTag:        user.UserTag,
		CreatedAt:      timestamppb.New(user.CreatedAt),
		FollowersCount: user.FollowersCount,
		IsSubscribed:   user.IsSubscribed,
	}
	if user.Description != nil {
		description := *user.Description
		response.Description = &description
	}
	if user.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
		response.AvatarUrl = &avatarURL
	}
	return response
}

func (s *Server) toProtoUserSearchResponse(users []domain.User) *userv1.SearchUsersResponse {
	response := &userv1.SearchUsersResponse{Users: make([]*userv1.UserSearchItem, 0, len(users))}
	for _, user := range users {
		item := &userv1.UserSearchItem{UserId: int32(user.ID), Name: user.Name, UserTag: user.UserTag}
		if user.Description != nil {
			description := *user.Description
			item.Description = &description
		}
		if user.AvatarURL != nil {
			avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
			item.AvatarUrl = &avatarURL
		}
		response.Users = append(response.Users, item)
	}
	return response
}
