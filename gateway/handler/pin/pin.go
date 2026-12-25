package pin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	client pinv1.PinServiceClient
	rpc    handler.RPC
}

func NewHandler(client pinv1.PinServiceClient, rpc handler.RPC) *Handler {
	return &Handler{
		client: client,
		rpc:    rpc,
	}
}

func (h *Handler) ServePins(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 4 && parts[3] == "search" {
		h.handlePinFeed(w, r)
		return
	}
	if len(parts) == 3 {
		if r.Method != http.MethodPost {
			handler.MethodNotAllowed(w)
			return
		}
		h.createPin(w, r)
		return
	}
	if len(parts) == 4 {
		pinID, valid := handler.ParseID(parts[3])
		if !valid {
			handler.WriteError(w, http.StatusBadRequest, "invalid pin id")
			return
		}
		switch r.Method {
		case http.MethodGet:
			request := &pinv1.GetPinRequest{PinId: int32(pinID)}
			response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.GetPinRequest) (*pinv1.PinResponse, error) {
				return h.client.GetPin(ctx, value)
			})
			if ok {
				handler.WriteJSON(w, http.StatusOK, dto.PinToHTTP(response))
			}
		case http.MethodPatch:
			h.updatePin(w, r, pinID)
		case http.MethodDelete:
			request := &pinv1.DeletePinRequest{PinId: int32(pinID)}
			_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.DeletePinRequest) (*emptypb.Empty, error) {
				return h.client.DeletePin(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			handler.MethodNotAllowed(w)
		}
		return
	}
	if len(parts) == 5 && parts[4] == "like" {
		h.handlePinLike(w, r, parts[3])
		return
	}
	if len(parts) == 5 && parts[4] == "likes" {
		h.handlePinLikeStats(w, r, parts[3])
		return
	}
	handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) createPin(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := handler.ParseRequestMediaType(w, r)
	if !ok {
		return
	}
	if mediaType != "multipart/form-data" {
		handler.WriteError(w, http.StatusUnsupportedMediaType, "ожидалась multipart/form-data")
		return
	}
	values, files, parsed := handler.ReadMultipart(w, r,
		map[string]bool{"name": true, "description": true, "tags": true},
		map[string]bool{"image": true}, "image")
	if !parsed {
		return
	}
	defer handler.MultipartDone(r)
	name := strings.TrimSpace(values["name"])
	if name == "" || utf8.RuneCountInString(name) > 255 {
		handler.WriteError(w, http.StatusBadRequest, "invalid pin data")
		return
	}
	var description *string
	if raw, exists := values["description"]; exists {
		value := raw
		description = &value
	}
	var tags []string
	if rawTags := strings.TrimSpace(values["tags"]); rawTags != "" {
		if err := json.Unmarshal([]byte(rawTags), &tags); err != nil {
			handler.WriteError(w, http.StatusBadRequest, "tags must be a JSON array of strings")
			return
		}
	}
	imageData, ok := handler.ReadFileBytes(w, files["image"])
	if !ok {
		return
	}
	request := &pinv1.CreatePinRequest{Name: name, Description: description, Tags: tags, ImageData: imageData}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.CreatePinRequest) (*pinv1.PinResponse, error) {
		return h.client.CreatePin(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusCreated, dto.PinToHTTP(response))
	}
}

func (h *Handler) updatePin(w http.ResponseWriter, r *http.Request, pinID int) {
	body, ok := handler.ReadJSON[dto.UpdatePinHTTPRequest](w, r)
	if !ok {
		return
	}
	description, isNull, err := handler.ParseUpdateNullableString(body.Description)
	if err != nil {
		handler.WriteError(w, http.StatusBadRequest, "invalid pin data")
		return
	}
	if body.ClearDescription && body.Description != nil && !isNull {
		handler.WriteError(w, http.StatusBadRequest, "нельзя одновременно задать и очистить описание")
		return
	}
	request := &pinv1.UpdatePinRequest{
		PinId:            int32(pinID),
		Name:             dto.CloneString(body.Name),
		Description:      description,
		ClearDescription: body.ClearDescription || isNull,
	}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.UpdatePinRequest) (*pinv1.PinResponse, error) {
		return h.client.UpdatePin(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.PinToHTTP(response))
	}
}
