package gateway

import (
	"context"
	"net/http"

	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) handleDesks(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case len(parts) == 3:
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		h.createDesk(w, r)

	case len(parts) == 4 && parts[3] == "me":
		h.listOwnDesks(w, r)

	case len(parts) == 4 && parts[3] == "search":
		h.searchDesks(w, r)

	case len(parts) == 4:
		h.handleDeskByID(w, r, parts[3])

	case len(parts) == 6 && parts[4] == "pins" && parts[5] == "preview":
		h.getDeskPreview(w, r, parts[3])

	case len(parts) == 6 && parts[4] == "pins":
		h.changeDeskPin(w, r, parts[3], parts[5])

	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) listOwnDesks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.ListOwnDesks(ctx, emptyPayload())
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) searchDesks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	query, valid := parseSearchQuery(r)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid search parameters")
		return
	}
	payload, _ := newPayload(query)

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.SearchDesks(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) handleDeskByID(w http.ResponseWriter, r *http.Request, rawDeskID string) {
	deskID, valid := parseID(rawDeskID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор доски")
		return
	}
	payload, _ := newPayload(map[string]any{"desk_id": deskID})

	switch r.Method {
	case http.MethodGet:
		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.pin.GetDesk(ctx, payload)
		})
		if ok {
			writeRPCJSON(w, http.StatusOK, response)
		}

	case http.MethodPatch:
		h.updateDesk(w, r, deskID)

	case http.MethodDelete:
		_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.pin.DeleteDesk(ctx, payload)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}

	default:
		methodNotAllowed(w)
	}
}

func (h *Handler) getDeskPreview(w http.ResponseWriter, r *http.Request, rawDeskID string) {
	deskID, valid := parseID(rawDeskID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный идентификатор доски")
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	payload, _ := newPayload(map[string]any{"desk_id": deskID})
	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.GetDeskPreview(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}

func (h *Handler) changeDeskPin(
	w http.ResponseWriter,
	r *http.Request,
	rawDeskID string,
	rawPinID string,
) {
	deskID, deskOK := parseID(rawDeskID)
	pinID, pinOK := parseID(rawPinID)
	if !deskOK || !pinOK {
		writeError(w, http.StatusBadRequest, "некорректные идентификаторы доски и пина")
		return
	}

	payload, _ := newPayload(map[string]any{"desk_id": deskID, "pin_id": pinID})
	var invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error)
	switch r.Method {
	case http.MethodPost:
		invoke = h.pin.AddPinToDesk
	case http.MethodDelete:
		invoke = h.pin.RemovePinFromDesk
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

func (h *Handler) createDesk(w http.ResponseWriter, r *http.Request) {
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
			map[string]bool{"name": true, "description": true, "entry_status": true},
			map[string]bool{"avatar": true},
			"",
		)
		if !parsed {
			return
		}
		defer multipartDone(r)

		body = make(map[string]any, len(values)+1)
		setFormText(body, values, "name")
		setFormText(body, values, "description")

		if raw, exists := values["entry_status"]; exists {
			statusValue, valid := parseFormInt(w, raw, "entry_status", 16)
			if !valid {
				return
			}
			body["entry_status"] = statusValue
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
		writeError(w, http.StatusBadRequest, "Некорректные данные доски")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.CreateDesk(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusCreated, response)
	}
}

func (h *Handler) updateDesk(w http.ResponseWriter, r *http.Request, deskID int) {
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
				"name":          true,
				"description":   true,
				"entry_status":  true,
				"remove_avatar": true,
			},
			map[string]bool{"avatar": true},
			"",
		)
		if !parsed {
			return
		}
		defer multipartDone(r)

		body = make(map[string]any, len(values)+2)
		for _, field := range []string{"name", "description"} {
			setFormText(body, values, field)
		}

		if raw, exists := values["entry_status"]; exists {
			statusValue, valid := parseFormInt(w, raw, "entry_status", 16)
			if !valid {
				return
			}
			body["entry_status"] = statusValue
		}

		if raw, exists := values["remove_avatar"]; exists {
			remove, valid := parseBoolField(raw)
			if !valid {
				writeError(w, http.StatusBadRequest, "Некорректное значение remove_avatar")
				return
			}
			body["remove_avatar"] = remove
		}

		if files["avatar"] != nil {
			if body["remove_avatar"] == true {
				writeError(w, http.StatusBadRequest, "Нельзя одновременно загрузить и удалить аватар")
				return
			}
			fileData, valid := readFileBase64(w, files["avatar"])
			if !valid {
				return
			}
			body["file_data"] = fileData
		}
	}

	body["desk_id"] = deskID
	payload, err := newPayload(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Некорректные данные доски")
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.pin.UpdateDesk(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusOK, response)
	}
}
