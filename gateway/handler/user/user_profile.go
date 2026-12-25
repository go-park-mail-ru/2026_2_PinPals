package user

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		request := &userv1.GetMeRequest{}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.GetMeRequest) (*userv1.UserProfileResponse, error) {
			return h.client.GetMe(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.UserProfileToHTTP(response))
		}
	case http.MethodPatch:
		h.updateMe(w, r)
	case http.MethodDelete:
		request := &userv1.DeleteMeRequest{}
		_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.DeleteMeRequest) (*emptypb.Empty, error) {
			return h.client.DeleteMe(ctx, value)
		})
		if ok {
			middleware.ClearAuthCookies(w, h.secureCookies)
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		handler.MethodNotAllowed(w)
	}
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := handler.ParseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input dto.UserUpdateHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = handler.ReadJSON[dto.UserUpdateHTTPRequest](w, r)
		if !ok {
			return
		}
		if input.FileData != "" {
			avatarData, ok = handler.DecodeBase64File(w, input.FileData)
			if !ok {
				return
			}
		}
	} else {
		values, files, parsed := handler.ReadMultipart(w, r,
			map[string]bool{"name": true, "user_tag": true, "description": true, "clear_description": true, "birth_date": true, "remove_avatar": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer handler.MultipartDone(r)
		if v, exists := values["birth_date"]; exists {
			input.BirthDate = json.RawMessage(handler.StrconvQuote(v))
		}
		if value, exists := values["name"]; exists {
			input.Name = handler.StringPointer(strings.TrimSpace(value))
		}
		if value, exists := values["user_tag"]; exists {
			input.UserTag = handler.StringPointer(strings.TrimSpace(value))
		}
		if value, exists := values["description"]; exists {
			if strings.TrimSpace(value) == "" {
				input.ClearDescription = true
			} else {
				input.Description = json.RawMessage(handler.StrconvQuote(strings.TrimSpace(value)))
			}
		}
		if value, exists := values["clear_description"]; exists {
			flag, valid := handler.ParseBoolField(value)
			if !valid {
				handler.WriteError(w, http.StatusBadRequest, "некорректное значение clear_description")
				return
			}
			input.ClearDescription = input.ClearDescription || flag
		}
		if value, exists := values["remove_avatar"]; exists {
			flag, valid := handler.ParseBoolField(value)
			if !valid {
				handler.WriteError(w, http.StatusBadRequest, "некорректное значение remove_avatar")
				return
			}
			input.RemoveAvatar = flag
		}
		if files["avatar"] != nil {
			avatarData, ok = handler.ReadFileBytes(w, files["avatar"])
			if !ok {
				return
			}
		}
	}
	if input.RemoveAvatar && len(avatarData) > 0 {
		handler.WriteError(w, http.StatusBadRequest, "нельзя одновременно загрузить и удалить аватар")
		return
	}
	description, nullDescription, err := handler.ParseUpdateNullableString(input.Description)
	if err != nil {
		handler.WriteError(w, http.StatusBadRequest, "некорректное описание профиля")
		return
	}
	if input.ClearDescription && input.Description != nil && !nullDescription {
		handler.WriteError(w, http.StatusBadRequest, "нельзя одновременно задать и очистить описание")
		return
	}
	request := &userv1.UpdateMeRequest{
		Name:             dto.CloneString(input.Name),
		UserTag:          dto.CloneString(input.UserTag),
		Description:      description,
		ClearDescription: input.ClearDescription || nullDescription,
		RemoveAvatar:     input.RemoveAvatar,
		AvatarData:       avatarData,
	}
	if input.BirthDate != nil {
		var value string
		if json.Unmarshal(input.BirthDate, &value) != nil {
			handler.WriteError(w, 400, "некорректная дата рождения")
			return
		}
		request.BirthDate, err = handler.ParseBirthDate(value)
		if err != nil {
			handler.WriteError(w, 400, "некорректная дата рождения")
			return
		}
	}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.UpdateMeRequest) (*userv1.UserProfileResponse, error) {
		return h.client.UpdateMe(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.UserProfileToHTTP(response))
	}
}
