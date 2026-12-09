package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type listPinsHTTPRequest struct {
	Limit  *int `json:"limit,omitempty"`
	Cursor *struct {
		CreatedAt time.Time `json:"created_at"`
		ID        int       `json:"id"`
	} `json:"cursor,omitempty"`
}

type updatePinHTTPRequest struct {
	Name             *string         `json:"name,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
}

func (h *Handler) handlePins(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 4 && parts[3] == "search" {
		switch r.Method {
		case http.MethodGet:
			query, limit, offset, valid := parseSearchQuery(r)
			if !valid {
				writeError(w, http.StatusBadRequest, "invalid search parameters")
				return
			}
			request := &pinv1.SearchPinsRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.SearchPinsRequest) (*pinv1.SearchPinsResponse, error) {
				return h.pin.SearchPins(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, pinSearchToHTTP(response))
			}
		case http.MethodPost:
			body, ok := readJSON[listPinsHTTPRequest](w, r)
			if !ok {
				return
			}
			request := &pinv1.ListPinsRequest{}
			if body.Limit != nil {
				if *body.Limit < 1 || *body.Limit > 100 {
					writeError(w, http.StatusBadRequest, "invalid pagination")
					return
				}
				limit := int32(*body.Limit)
				request.Limit = &limit
			}
			if body.Cursor != nil {
				if body.Cursor.ID < 1 || int64(body.Cursor.ID) > math.MaxInt32 || body.Cursor.CreatedAt.IsZero() {
					writeError(w, http.StatusBadRequest, "invalid pagination")
					return
				}
				request.Cursor = &pinv1.PinCursor{CreatedAt: timestamppb.New(body.Cursor.CreatedAt), Id: int32(body.Cursor.ID)}
			}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.ListPinsRequest) (*pinv1.PinListResponse, error) {
				return h.pin.ListPins(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, pinListToHTTP(response))
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 3 {
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		h.createPin(w, r)
		return
	}
	if len(parts) == 4 {
		pinID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid pin id")
			return
		}
		switch r.Method {
		case http.MethodGet:
			request := &pinv1.GetPinRequest{PinId: int32(pinID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.GetPinRequest) (*pinv1.PinResponse, error) {
				return h.pin.GetPin(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, pinToHTTP(response))
			}
		case http.MethodPatch:
			body, ok := readJSON[updatePinHTTPRequest](w, r)
			if !ok {
				return
			}
			description, isNull, err := parseUpdateNullableString(body.Description)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid pin data")
				return
			}
			if body.ClearDescription && body.Description != nil && !isNull {
				writeError(w, http.StatusBadRequest, "нельзя одновременно задать и очистить описание")
				return
			}
			request := &pinv1.UpdatePinRequest{
				PinId:            int32(pinID),
				Name:             cloneString(body.Name),
				Description:      description,
				ClearDescription: body.ClearDescription || isNull,
			}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.UpdatePinRequest) (*pinv1.PinResponse, error) {
				return h.pin.UpdatePin(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, pinToHTTP(response))
			}
		case http.MethodDelete:
			request := &pinv1.DeletePinRequest{PinId: int32(pinID)}
			_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.DeletePinRequest) (*emptypb.Empty, error) {
				return h.pin.DeletePin(ctx, value)
			})
			if ok {
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 5 && parts[4] == "like" {
		pinID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid pin id")
			return
		}
		switch r.Method {
		case http.MethodPost:
			request := &pinv1.AddLikeRequest{PinId: int32(pinID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.AddLikeRequest) (*pinv1.LikeStatsResponse, error) {
				return h.pin.AddLike(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, likeStatsToHTTP(response))
			}
		case http.MethodDelete:
			request := &pinv1.RemoveLikeRequest{PinId: int32(pinID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.RemoveLikeRequest) (*pinv1.LikeStatsResponse, error) {
				return h.pin.RemoveLike(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusOK, likeStatsToHTTP(response))
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 5 && parts[4] == "likes" {
		pinID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid pin id")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		request := &pinv1.GetLikeStatsRequest{PinId: int32(pinID)}
		response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.GetLikeStatsRequest) (*pinv1.LikeStatsResponse, error) {
			return h.pin.GetLikeStats(ctx, value)
		})
		if ok {
			writeJSON(w, http.StatusOK, likeStatsToHTTP(response))
		}
		return
	}
	writeError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) createPin(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := parseRequestMediaType(w, r)
	if !ok {
		return
	}
	if mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "ожидалась multipart/form-data")
		return
	}
	values, files, parsed := readMultipart(w, r,
		map[string]bool{"name": true, "description": true, "tags": true},
		map[string]bool{"image": true}, "image")
	if !parsed {
		return
	}
	defer multipartDone(r)
	name := strings.TrimSpace(values["name"])
	if name == "" || utf8.RuneCountInString(name) > 255 {
		writeError(w, http.StatusBadRequest, "invalid pin data")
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
			writeError(w, http.StatusBadRequest, "tags must be a JSON array of strings")
			return
		}
	}
	imageData, ok := readFileBytes(w, files["image"])
	if !ok {
		return
	}
	request := &pinv1.CreatePinRequest{Name: name, Description: description, Tags: tags, ImageData: imageData}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.CreatePinRequest) (*pinv1.PinResponse, error) {
		return h.pin.CreatePin(ctx, value)
	})
	if ok {
		writeJSON(w, http.StatusCreated, pinToHTTP(response))
	}
}

func (h *Handler) handleImage(w http.ResponseWriter, r *http.Request, filename string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w)
		return
	}
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		writeError(w, http.StatusBadRequest, "Некорректное имя файла изображения")
		return
	}
	request := &pinv1.GetImageRequest{Filename: filename}
	response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *pinv1.GetImageRequest) (*pinv1.GetImageResponse, error) {
		return h.pin.GetImage(ctx, value)
	})
	if !ok {
		return
	}
	if response.GetContentType() != "" {
		w.Header().Set("Content-Type", response.GetContentType())
	}
	modifiedAt := time.Time{}
	if response.GetModifiedAt() != nil {
		modifiedAt = response.GetModifiedAt().AsTime()
	}
	http.ServeContent(w, r, filename, modifiedAt, bytes.NewReader(response.GetFileData()))
}
