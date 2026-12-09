package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	pinv1 "2026_2_PinPals/gen/pin/v1"
	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/protobuf/types/known/emptypb"
)

type userUpdateHTTPRequest struct {
	Name             *string         `json:"name,omitempty"`
	UserTag          *string         `json:"user_tag,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
	RemoveAvatar     bool            `json:"remove_avatar,omitempty"`
	FileData         string          `json:"file_data,omitempty"`
}

func (h *Handler) handleUsers(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 4 && parts[3] == "me" {
		switch r.Method {
		case http.MethodGet:
			request := &userv1.GetMeRequest{}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.GetMeRequest) (*userv1.UserProfileResponse, error) {
				return h.user.GetMe(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, userProfileToHTTP(response))
			}
		case http.MethodPatch:
			h.updateMe(w, r)
		case http.MethodDelete:
			request := &userv1.DeleteMeRequest{}
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.DeleteMeRequest) (*emptypb.Empty, error) {
				return h.user.DeleteMe(ctx, value)
			})
			if ok {
				middleware.ClearAuthCookies(w, h.cfg.secureCookies)
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 4 && parts[3] == "search" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		query, limit, offset, valid := parseSearchQuery(r)
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректные параметры поиска")
			return
		}
		request := &userv1.SearchUsersRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.SearchUsersRequest) (*userv1.SearchUsersResponse, error) {
			return h.user.SearchUsers(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, userSearchToHTTP(response))
		}
		return
	}
	if len(parts) == 5 && parts[4] == "subscription" {
		userID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
			return
		}
		request := &userv1.SubscribeRequest{UserId: int32(userID)}
		switch r.Method {
		case http.MethodPost:
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.SubscribeRequest) (*emptypb.Empty, error) {
				return h.user.Subscribe(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		case http.MethodDelete:
			unsubscribeRequest := &userv1.UnsubscribeRequest{UserId: int32(userID)}
			_, ok := callRPC(h, w, r, unsubscribeRequest, func(ctx context.Context, value *userv1.UnsubscribeRequest) (*emptypb.Empty, error) {
				return h.user.Unsubscribe(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 4 {
		userID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		request := &userv1.GetUserRequest{UserId: int32(userID)}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.GetUserRequest) (*userv1.PublicUserResponse, error) {
			return h.user.GetUser(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, publicUserToHTTP(response))
		}
		return
	}
	writeError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := parseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input userUpdateHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = readJSON[userUpdateHTTPRequest](w, r)
		if !ok {
			return
		}
		if input.FileData != "" {
			avatarData, ok = decodeBase64File(w, input.FileData)
			if !ok {
				return
			}
		}
	} else {
		values, files, parsed := readMultipart(w, r,
			map[string]bool{"name": true, "user_tag": true, "description": true, "clear_description": true, "remove_avatar": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer multipartDone(r)
		if value, exists := values["name"]; exists {
			input.Name = stringPointer(strings.TrimSpace(value))
		}
		if value, exists := values["user_tag"]; exists {
			input.UserTag = stringPointer(strings.TrimSpace(value))
		}
		if value, exists := values["description"]; exists {
			if strings.TrimSpace(value) == "" {
				input.ClearDescription = true
			} else {
				input.Description = json.RawMessage(strconvQuote(strings.TrimSpace(value)))
			}
		}
		if value, exists := values["clear_description"]; exists {
			flag, valid := parseBoolField(value)
			if !valid {
				writeError(w, http.StatusBadRequest, "некорректное значение clear_description")
				return
			}
			input.ClearDescription = input.ClearDescription || flag
		}
		if value, exists := values["remove_avatar"]; exists {
			flag, valid := parseBoolField(value)
			if !valid {
				writeError(w, http.StatusBadRequest, "некорректное значение remove_avatar")
				return
			}
			input.RemoveAvatar = flag
		}
		if files["avatar"] != nil {
			avatarData, ok = readFileBytes(w, files["avatar"])
			if !ok {
				return
			}
		}
	}
	if input.RemoveAvatar && len(avatarData) > 0 {
		writeError(w, http.StatusBadRequest, "нельзя одновременно загрузить и удалить аватар")
		return
	}
	description, nullDescription, err := parseUpdateNullableString(input.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректное описание профиля")
		return
	}
	if input.ClearDescription && input.Description != nil && !nullDescription {
		writeError(w, http.StatusBadRequest, "нельзя одновременно задать и очистить описание")
		return
	}
	request := &userv1.UpdateMeRequest{
		Name:             cloneString(input.Name),
		UserTag:          cloneString(input.UserTag),
		Description:      description,
		ClearDescription: input.ClearDescription || nullDescription,
		RemoveAvatar:     input.RemoveAvatar,
		AvatarData:       avatarData,
	}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *userv1.UpdateMeRequest) (*userv1.UserProfileResponse, error) {
		return h.user.UpdateMe(ctx, value)
	})
	if ok {
		writeJSON(w, http.StatusOK, userProfileToHTTP(response))
	}
}

func (h *Handler) handlePublicDesks(w http.ResponseWriter, r *http.Request, rawUserID string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	userID, valid := parseID(rawUserID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}
	request := &pinv1.ListPublicDesksRequest{UserId: int32(userID)}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.ListPublicDesksRequest) (*pinv1.DeskListResponse, error) {
		return h.pin.ListPublicDesks(ctx, value)
	})
	if ok {
		writeJSON(w, http.StatusOK, deskListToHTTP(response))
	}
}

func stringPointer(value string) *string {
	return &value
}

func strconvQuote(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
