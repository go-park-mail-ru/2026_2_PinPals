package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) handlePins(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 4 && parts[3] == "search" {
		switch r.Method {
		case http.MethodGet:
			query, ok := parseSearchQuery(r)
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid search parameters")
				return
			}

			payload, _ := newPayload(query)

			response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.SearchPins(ctx, payload)
			})

			if ok {
				writeRPCJSON(w, http.StatusOK, response)
			}

		case http.MethodPost:
			body, ok := readJSONMap(w, r)
			if !ok {
				return
			}

			payload, _ := newPayload(body)

			response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.ListPins(ctx, payload)
			})

			if ok {
				writeRPCJSON(w, http.StatusOK, response)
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

		payload, _ := newPayload(map[string]any{
			"pin_id": pinID,
		})

		switch r.Method {
		case http.MethodGet:
			response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.GetPin(ctx, payload)
			})

			if ok {
				writeRPCJSON(w, http.StatusOK, response)
			}

		case http.MethodPatch:
			body, ok := readJSONMap(w, r)
			if !ok {
				return
			}

			body["pin_id"] = pinID
			payload, _ = newPayload(body)

			response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.UpdatePin(ctx, payload)
			})

			if ok {
				writeRPCJSON(w, http.StatusOK, response)
			}

		case http.MethodDelete:
			_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.DeletePin(ctx, payload)
			})

			if ok {
				w.WriteHeader(http.StatusNoContent)
			}

		default:
			methodNotAllowed(w)
		}
		return
	}

	if len(parts) == 5 && (parts[4] == "like" || parts[4] == "likes") {
		pinID, valid := parseID(parts[3])
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid pin id")
			return
		}

		payload, _ := newPayload(map[string]any{
			"pin_id": pinID,
		})

		if parts[4] == "likes" && r.Method == http.MethodGet {
			response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
				return h.pin.GetLikeStats(ctx, payload)
			})

			if ok {
				writeRPCJSON(w, http.StatusOK, response)
			}
			return
		}

		var call func(context.Context, *structpb.Struct) (*structpb.Struct, error)

		if r.Method == http.MethodPost && parts[4] == "like" {
			call = func(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
				return h.pin.AddLike(ctx, payload)
			}
		} else if r.Method == http.MethodDelete && parts[4] == "like" {
			call = func(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
				return h.pin.RemoveLike(ctx, payload)
			}
		} else {
			methodNotAllowed(w)
			return
		}

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return call(ctx, payload)
		})

		if ok {
			writeRPCJSON(w, http.StatusOK, response)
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

	var body map[string]any

	if mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "ожидалась multipart/form-data")
		return
	}

	values, files, parsed := readMultipart(
		w,
		r,
		map[string]bool{
			"name":        true,
			"description": true,
			"tags":        true,
		},
		map[string]bool{
			"image": true,
		},
		"image",
	)

	if !parsed {
		return
	}

	defer multipartDone(r)

	body = map[string]any{
		"name": strings.TrimSpace(values["name"]),
	}

	if description, exists := values["description"]; exists {
		body["description"] = description
	}

	if rawTags := strings.TrimSpace(values["tags"]); rawTags != "" {
		var tags []string

		if err := json.Unmarshal([]byte(rawTags), &tags); err != nil {
			writeError(w, http.StatusBadRequest, "tags must be a JSON array of strings")
			return
		}

		body["tags"] = tags
	}

	fileData, ok := readFileBase64(w, files["image"])
	if !ok {
		return
	}

	body["file_data"] = fileData

	if strings.TrimSpace(values["name"]) == "" ||
		len([]rune(strings.TrimSpace(values["name"]))) > 255 {
		writeError(w, http.StatusBadRequest, "invalid pin data")
		return
	}

	payload, err := newPayload(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid pin data")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.CreatePin(ctx, payload)
	})

	if ok {
		writeRPCJSON(w, http.StatusCreated, response)
	}
}

func (h *Handler) handleImage(w http.ResponseWriter, r *http.Request, filename string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w)
		return
	}

	if filename == "" ||
		strings.Contains(filename, "/") ||
		strings.Contains(filename, "\\") {
		writeError(w, http.StatusBadRequest, "Некорректное имя файла изображения")
		return
	}

	payload, _ := newPayload(map[string]any{
		"filename": filename,
	})

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.GetImage(ctx, payload)
	})

	if !ok {
		return
	}

	result := response.AsMap()

	encoded, _ := result["file_data"].(string)
	contentType, _ := result["content_type"].(string)
	modifiedAtRaw, _ := result["modified_at"].(string)

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		h.logger.Error(
			"pin service returned invalid image payload",
			"filename", filename,
			"error", err,
		)
		writeError(w, http.StatusBadGateway, "не удалось получить изображение")
		return
	}

	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	modifiedAt, _ := time.Parse(time.RFC3339Nano, modifiedAtRaw)

	http.ServeContent(
		w,
		r,
		filename,
		modifiedAt,
		bytes.NewReader(data),
	)
}
