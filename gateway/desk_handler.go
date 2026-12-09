package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

type createDeskHTTPRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	EntryStatus int16   `json:"entry_status"`
	FileData    string  `json:"file_data,omitempty"`
}

type updateDeskHTTPRequest struct {
	Name             *string         `json:"name,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
	EntryStatus      *int16          `json:"entry_status,omitempty"`
	RemoveAvatar     bool            `json:"remove_avatar,omitempty"`
	FileData         string          `json:"file_data,omitempty"`
}

func (h *Handler) handleDesks(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 3 {
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		h.createDesk(w, r)
		return
	}
	if len(parts) == 4 && parts[3] == "me" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		request := &pinv1.ListOwnDesksRequest{}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.ListOwnDesksRequest) (*pinv1.DeskListResponse, error) {
			return h.pin.ListOwnDesks(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, deskListToHTTP(response))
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
			writeError(w, http.StatusBadRequest, "invalid search parameters")
			return
		}
		request := &pinv1.SearchDesksRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.SearchDesksRequest) (*pinv1.DeskListResponse, error) {
			return h.pin.SearchDesks(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, deskListToHTTP(response))
		}
		return
	}
	if len(parts) == 4 {
		deskID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректный идентификатор доски")
			return
		}
		switch r.Method {
		case http.MethodGet:
			request := &pinv1.GetDeskRequest{DeskId: int32(deskID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.GetDeskRequest) (*pinv1.DeskResponse, error) {
				return h.pin.GetDesk(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, deskToHTTP(response))
			}
		case http.MethodPatch:
			h.updateDesk(w, r, deskID)
		case http.MethodDelete:
			request := &pinv1.DeleteDeskRequest{DeskId: int32(deskID)}
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.DeleteDeskRequest) (*emptypb.Empty, error) {
				return h.pin.DeleteDesk(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 6 && parts[4] == "pins" && parts[5] == "preview" {
		deskID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректный идентификатор доски")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		request := &pinv1.GetDeskPreviewRequest{DeskId: int32(deskID)}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.GetDeskPreviewRequest) (*pinv1.DeskPreviewResponse, error) {
			return h.pin.GetDeskPreview(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, deskPreviewToHTTP(response))
		}
		return
	}
	if len(parts) == 6 && parts[4] == "pins" {
		deskID, deskOK := parseID(parts[3])
		pinID, pinOK := parseID(parts[5])
		if !deskOK || !pinOK {
			writeError(w, http.StatusBadRequest, "некорректные идентификаторы доски и пина")
			return
		}
		switch r.Method {
		case http.MethodPost:
			request := &pinv1.AddPinToDeskRequest{DeskId: int32(deskID), PinId: int32(pinID)}
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.AddPinToDeskRequest) (*emptypb.Empty, error) {
				return h.pin.AddPinToDesk(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		case http.MethodDelete:
			request := &pinv1.RemovePinFromDeskRequest{DeskId: int32(deskID), PinId: int32(pinID)}
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.RemovePinFromDeskRequest) (*emptypb.Empty, error) {
				return h.pin.RemovePinFromDesk(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	writeError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) createDesk(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := parseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input createDeskHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = readJSON[createDeskHTTPRequest](w, r)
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
			map[string]bool{"name": true, "description": true, "entry_status": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer multipartDone(r)
		input.Name = strings.TrimSpace(values["name"])
		if value, exists := values["description"]; exists {
			input.Description = stringPointer(value)
		}
		if value, exists := values["entry_status"]; exists {
			parsedStatus, valid := parseFormInt(w, value, "entry_status", 16)
			if !valid {
				return
			}
			input.EntryStatus = int16(parsedStatus)
		}
		if files["avatar"] != nil {
			avatarData, ok = readFileBytes(w, files["avatar"])
			if !ok {
				return
			}
		}
	}
	request := &pinv1.CreateDeskRequest{
		Name:        strings.TrimSpace(input.Name),
		Description: cloneString(input.Description),
		EntryStatus: int32(input.EntryStatus),
		AvatarData:  avatarData,
	}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.CreateDeskRequest) (*pinv1.DeskResponse, error) {
		return h.pin.CreateDesk(ctx, value)
	})
	if ok {
		writeJSON(w, http.StatusCreated, deskToHTTP(response))
	}
}

func (h *Handler) updateDesk(w http.ResponseWriter, r *http.Request, deskID int) {
	mediaType, ok := parseRequestMediaType(w, r)
	if !ok {
		return
	}
	var input updateDeskHTTPRequest
	var avatarData []byte
	if mediaType == "application/json" {
		input, ok = readJSON[updateDeskHTTPRequest](w, r)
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
			map[string]bool{"name": true, "description": true, "clear_description": true, "entry_status": true, "remove_avatar": true},
			map[string]bool{"avatar": true}, "")
		if !parsed {
			return
		}
		defer multipartDone(r)
		if value, exists := values["name"]; exists {
			input.Name = stringPointer(strings.TrimSpace(value))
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
				writeError(w, http.StatusBadRequest, "Некорректное значение clear_description")
				return
			}
			input.ClearDescription = input.ClearDescription || flag
		}
		if value, exists := values["entry_status"]; exists {
			parsedStatus, valid := parseFormInt(w, value, "entry_status", 16)
			if !valid {
				return
			}
			entryStatus := int16(parsedStatus)
			input.EntryStatus = &entryStatus
		}
		if value, exists := values["remove_avatar"]; exists {
			flag, valid := parseBoolField(value)
			if !valid {
				writeError(w, http.StatusBadRequest, "Некорректное значение remove_avatar")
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
	description, isNull, err := parseUpdateNullableString(input.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Некорректные данные доски")
		return
	}
	if input.ClearDescription && input.Description != nil && !isNull {
		writeError(w, http.StatusBadRequest, "Нельзя одновременно задать и очистить описание")
		return
	}
	if input.RemoveAvatar && len(avatarData) > 0 {
		writeError(w, http.StatusBadRequest, "Нельзя одновременно загрузить и удалить аватар")
		return
	}
	request := &pinv1.UpdateDeskRequest{
		DeskId:           int32(deskID),
		Name:             cloneString(input.Name),
		Description:      description,
		ClearDescription: input.ClearDescription || isNull,
		RemoveAvatar:     input.RemoveAvatar,
		AvatarData:       avatarData,
	}
	if input.EntryStatus != nil {
		entryStatus := int32(*input.EntryStatus)
		request.EntryStatus = &entryStatus
	}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.UpdateDeskRequest) (*pinv1.DeskResponse, error) {
		return h.pin.UpdateDesk(ctx, value)
	})
	if ok {
		writeJSON(w, http.StatusOK, deskToHTTP(response))
	}
}
