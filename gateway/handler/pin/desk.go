package pin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) ServeDesks(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 3 {
		if r.Method != http.MethodPost {
			handler.MethodNotAllowed(w)
			return
		}
		h.createDesk(w, r)
		return
	}
	if len(parts) == 4 && parts[3] == "me" {
		h.listOwnDesks(w, r)
		return
	}
	if len(parts) == 4 && parts[3] == "search" {
		h.searchDesks(w, r)
		return
	}
	if len(parts) == 4 {
		deskID, valid := handler.ParseID(parts[3])
		if !valid {
			handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор доски")
			return
		}
		switch r.Method {
		case http.MethodGet:
			request := &pinv1.GetDeskRequest{DeskId: int32(deskID)}
			response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.GetDeskRequest) (*pinv1.DeskResponse, error) {
				return h.client.GetDesk(ctx, value)
			})
			if ok {
				handler.WriteJSON(w, http.StatusOK, dto.DeskToHTTP(response))
			}
		case http.MethodPatch:
			h.updateDesk(w, r, deskID)
		case http.MethodDelete:
			request := &pinv1.DeleteDeskRequest{DeskId: int32(deskID)}
			_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.DeleteDeskRequest) (*emptypb.Empty, error) {
				return h.client.DeleteDesk(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			handler.MethodNotAllowed(w)
		}
		return
	}
	if len(parts) == 6 && parts[4] == "pins" && parts[5] == "preview" {
		h.handleDeskPreview(w, r, parts[3])
		return
	}
	if len(parts) == 6 && parts[4] == "pins" {
		h.handleDeskPins(w, r, parts[3], parts[5])
		return
	}
	handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) createDesk(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := handler.ParseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input dto.CreateDeskHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = handler.ReadJSON[dto.CreateDeskHTTPRequest](w, r)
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
			map[string]bool{"name": true, "description": true, "entry_status": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer handler.MultipartDone(r)
		input.Name = strings.TrimSpace(values["name"])
		if value, exists := values["description"]; exists {
			input.Description = handler.StringPointer(value)
		}
		if value, exists := values["entry_status"]; exists {
			parsedStatus, valid := handler.ParseFormInt(w, value, "entry_status", 16)
			if !valid {
				return
			}
			input.EntryStatus = int16(parsedStatus)
		}
		if files["avatar"] != nil {
			avatarData, ok = handler.ReadFileBytes(w, files["avatar"])
			if !ok {
				return
			}
		}
	}
	request := &pinv1.CreateDeskRequest{
		Name:        strings.TrimSpace(input.Name),
		Description: dto.CloneString(input.Description),
		EntryStatus: int32(input.EntryStatus),
		AvatarData:  avatarData,
	}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.CreateDeskRequest) (*pinv1.DeskResponse, error) {
		return h.client.CreateDesk(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusCreated, dto.DeskToHTTP(response))
	}
}

func (h *Handler) updateDesk(w http.ResponseWriter, r *http.Request, deskID int) {
	mediaType, ok := handler.ParseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input dto.UpdateDeskHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = handler.ReadJSON[dto.UpdateDeskHTTPRequest](w, r)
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
			map[string]bool{"name": true, "description": true, "clear_description": true, "entry_status": true, "remove_avatar": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer handler.MultipartDone(r)
		if value, exists := values["name"]; exists {
			input.Name = handler.StringPointer(strings.TrimSpace(value))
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
				handler.WriteError(w, http.StatusBadRequest, "Некорректное значение clear_description")
				return
			}
			input.ClearDescription = input.ClearDescription || flag
		}
		if value, exists := values["entry_status"]; exists {
			parsedStatus, valid := handler.ParseFormInt(w, value, "entry_status", 16)
			if !valid {
				return
			}
			entryStatus := int16(parsedStatus)
			input.EntryStatus = &entryStatus
		}
		if value, exists := values["remove_avatar"]; exists {
			flag, valid := handler.ParseBoolField(value)
			if !valid {
				handler.WriteError(w, http.StatusBadRequest, "Некорректное значение remove_avatar")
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
	description, isNull, err := handler.ParseUpdateNullableString(input.Description)
	if err != nil {
		handler.WriteError(w, http.StatusBadRequest, "Некорректные данные доски")
		return
	}
	if input.ClearDescription && input.Description != nil && !isNull {
		handler.WriteError(w, http.StatusBadRequest, "Нельзя одновременно задать и очистить описание")
		return
	}
	if input.RemoveAvatar && len(avatarData) > 0 {
		handler.WriteError(w, http.StatusBadRequest, "Нельзя одновременно загрузить и удалить аватар")
		return
	}
	request := &pinv1.UpdateDeskRequest{
		DeskId:           int32(deskID),
		Name:             dto.CloneString(input.Name),
		Description:      description,
		ClearDescription: input.ClearDescription || isNull,
		RemoveAvatar:     input.RemoveAvatar,
		AvatarData:       avatarData,
	}
	if input.EntryStatus != nil {
		entryStatus := int32(*input.EntryStatus)
		request.EntryStatus = &entryStatus
	}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.UpdateDeskRequest) (*pinv1.DeskResponse, error) {
		return h.client.UpdateDesk(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.DeskToHTTP(response))
	}
}
