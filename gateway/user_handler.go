package gateway

import (
	"context"
	"net/http"
	"strings"

	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) handleUsers(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case len(parts) == 4 && parts[3] == "me":
		h.handleCurrentUser(w, r)
	case len(parts) == 4 && parts[3] == "search":
		h.searchUsers(w, r)
	case len(parts) == 5 && parts[4] == "subscription":
		h.handleSubscription(w, r, parts[3])
	case len(parts) == 4:
		h.getPublicUser(w, r, parts[3])
	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) handleCurrentUser(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.user.GetMe(ctx, emptyPayload())
		})
		if ok {
			writeRPCJSON(w, http.StatusOK, response)
		}

	case http.MethodPatch:
		h.updateMe(w, r)

	case http.MethodDelete:
		_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.user.DeleteMe(ctx, emptyPayload())
		})
		if ok {
			middleware.ClearAuthCookies(w, h.cfg.secureCookies)
			w.WriteHeader(http.StatusNoContent)
		}

	default:
		methodNotAllowed(w)
	}
}

func (h *Handler) searchUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	query, ok := parseSearchQuery(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "некорректные параметры поиска")
		return
	}

	payload, err := newPayload(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректные параметры поиска")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.user.SearchUsers(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) handleSubscription(w http.ResponseWriter, r *http.Request, rawUserID string) {
	userID, valid := parseID(rawUserID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}

	payload, err := newPayload(map[string]any{"user_id": userID})
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}

	var invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error)
	switch r.Method {
	case http.MethodPost:
		invoke = h.user.Subscribe
	case http.MethodDelete:
		invoke = h.user.Unsubscribe
	default:
		methodNotAllowed(w)
		return
	}

	_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return invoke(ctx, payload)
	})
	if ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) getPublicUser(w http.ResponseWriter, r *http.Request, rawUserID string) {
	userID, valid := parseID(rawUserID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	payload, err := newPayload(map[string]any{"user_id": userID})
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.user.GetUser(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := parseRequestMediaType(w, r)
	if !ok {
		return
	}

	var body map[string]any
	if mediaType == "application/json" {
		body, ok = readJSONMap(w, r)
		if !ok {
			return
		}
	} else {
		values, files, parsed := readMultipart(
			w,
			r,
			map[string]bool{
				"name":              true,
				"user_tag":          true,
				"description":       true,
				"clear_description": true,
				"remove_avatar":     true,
			},
			map[string]bool{"avatar": true},
			"",
		)
		if !parsed {
			return
		}
		defer multipartDone(r)

		body = make(map[string]any, len(values)+3)
		for key, value := range values {
			body[key] = value
		}

		_, descriptionPresent := values["description"]
		parsedFlags := make(map[string]bool, 2)
		for _, field := range []string{"clear_description", "remove_avatar"} {
			value, exists := values[field]
			if !exists {
				continue
			}

			parsedValue, valid := parseBoolField(value)
			if !valid {
				writeError(w, http.StatusBadRequest, "некорректное значение "+field)
				return
			}
			parsedFlags[field] = parsedValue
			body[field] = parsedValue
		}

		if parsedFlags["clear_description"] && descriptionPresent {
			writeError(w, http.StatusBadRequest, "нельзя одновременно задать и очистить описание")
			return
		}

		if descriptionPresent {
			description := strings.TrimSpace(values["description"])
			if description == "" {
				delete(body, "description")
				body["clear_description"] = true
			} else {
				body["description"] = description
			}
		}

		if parsedFlags["remove_avatar"] && files["avatar"] != nil {
			writeError(w, http.StatusBadRequest, "нельзя одновременно загрузить и удалить аватар")
			return
		}

		if files["avatar"] != nil {
			fileData, valid := readFileBase64(w, files["avatar"])
			if !valid {
				return
			}
			body["file_data"] = fileData
		}
	}

	payload, err := newPayload(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректные данные профиля")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.user.UpdateMe(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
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

	payload, err := newPayload(map[string]any{"user_id": userID})
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.ListPublicDesks(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}
