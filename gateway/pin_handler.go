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
	switch {
	case len(parts) == 4 && parts[3] == "search":
		h.searchPins(w, r)
	case len(parts) == 3:
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		h.createPin(w, r)
	case len(parts) == 4:
		h.handlePinByID(w, r, parts[3])
	case len(parts) == 5 && (parts[4] == "like" || parts[4] == "likes"):
		h.handlePinLikes(w, r, parts[3], parts[4])
	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) searchPins(w http.ResponseWriter, r *http.Request) {
	var (
		payload *structpb.Struct
		invoke  func(context.Context, *structpb.Struct) (*structpb.Struct, error)
	)

	switch r.Method {
	case http.MethodGet:
		query, valid := parseSearchQuery(r)
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid search parameters")
			return
		}
		payload, _ = newPayload(query)
		invoke = h.pin.SearchPins

	case http.MethodPost:
		body, valid := readJSONMap(w, r)
		if !valid {
			return
		}
		payload, _ = newPayload(body)
		invoke = h.pin.ListPins

	default:
		methodNotAllowed(w)
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return invoke(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) handlePinByID(w http.ResponseWriter, r *http.Request, rawPinID string) {
	pinID, valid := parseID(rawPinID)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid pin id")
		return
	}

	payload, _ := newPayload(map[string]any{"pin_id": pinID})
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
}

func (h *Handler) handlePinLikes(
	w http.ResponseWriter,
	r *http.Request,
	rawPinID string,
	action string,
) {
	pinID, valid := parseID(rawPinID)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid pin id")
		return
	}

	payload, _ := newPayload(map[string]any{"pin_id": pinID})
	if action == "likes" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.pin.GetLikeStats(ctx, payload)
		})
		if ok {
			writeRPCJSON(w, http.StatusOK, response)
		}
		return
	}

	var invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error)
	switch r.Method {
	case http.MethodPost:
		invoke = h.pin.AddLike
	case http.MethodDelete:
		invoke = h.pin.RemoveLike
	default:
		methodNotAllowed(w)
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return invoke(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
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

	values, files, parsed := readMultipart(
		w,
		r,
		map[string]bool{
			"name":        true,
			"description": true,
			"tags":        true,
		},
		map[string]bool{"image": true},
		"image",
	)
	if !parsed {
		return
	}
	defer multipartDone(r)

	body := map[string]any{"name": strings.TrimSpace(values["name"])}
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

	name := strings.TrimSpace(values["name"])
	if name == "" || len([]rune(name)) > 255 {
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
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		writeError(w, http.StatusBadRequest, "Некорректное имя файла изображения")
		return
	}

	payload, _ := newPayload(map[string]any{"filename": filename})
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
		h.logger.Error("pin service returned invalid image payload", "filename", filename, "error", err)
		writeError(w, http.StatusBadGateway, "не удалось получить изображение")
		return
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	modifiedAt, _ := time.Parse(time.RFC3339Nano, modifiedAtRaw)
	http.ServeContent(w, r, filename, modifiedAt, bytes.NewReader(data))
}
