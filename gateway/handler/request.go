package handler

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

const maxJSONBodySize = 2 << 20

func ReadJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var result T
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Header.Get("Content-Type") == "" {
		mediaType = "application/json"
	} else if err != nil {
		WriteError(w, http.StatusUnsupportedMediaType, "неподдерживаемый тип содержимого")
		return result, false
	}
	if mediaType != "application/json" {
		WriteError(w, http.StatusUnsupportedMediaType, "тип содержимого должен быть application/json")
		return result, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodySize)
	decoder := json.NewDecoder(r.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		writeDecodeError(w, err)
		return result, false
	}
	if len(raw) == 0 || raw[0] != '{' {
		WriteError(w, http.StatusBadRequest, "ожидался JSON-объект")
		return result, false
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "тело запроса должно содержать один JSON-объект")
		return result, false
	}
	strictDecoder := json.NewDecoder(strings.NewReader(string(raw)))
	strictDecoder.DisallowUnknownFields()
	if err := strictDecoder.Decode(&result); err != nil {
		writeDecodeError(w, err)
		return result, false
	}
	return result, true
}

func ParseRequestMediaType(w http.ResponseWriter, r *http.Request) (string, bool) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return "application/json", true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		WriteError(w, http.StatusUnsupportedMediaType, "неподдерживаемый тип содержимого")
		return "", false
	}
	if mediaType != "application/json" && mediaType != "multipart/form-data" {
		WriteError(w, http.StatusUnsupportedMediaType, "поддерживаются JSON и multipart/form-data")
		return "", false
	}
	return mediaType, true
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		WriteError(w, http.StatusRequestEntityTooLarge, "тело запроса слишком большое")
		return
	}
	WriteError(w, http.StatusBadRequest, "некорректный JSON")
}

func ParseID(value string) (int, bool) {
	id, err := strconv.Atoi(value)
	return id, err == nil && id > 0 && int64(id) <= math.MaxInt32
}

func ParseSearchQuery(r *http.Request) (string, int, int, bool) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 20
	offset := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return "", 0, 0, false
		}
		limit = parsed
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return "", 0, 0, false
		}
		offset = parsed
	}
	if query == "" || len([]rune(query)) > 100 || limit < 1 || limit > 100 || offset < 0 || int64(offset) > math.MaxInt32 {
		return "", 0, 0, false
	}
	return query, limit, offset, true
}

func parseNullableString(raw json.RawMessage) (*string, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, true, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false, err
	}
	return &value, false, nil
}

func ParseUpdateNullableString(raw json.RawMessage) (*string, bool, error) {
	value, clear, err := parseNullableString(raw)
	if err != nil {
		return nil, false, err
	}
	if value != nil && strings.TrimSpace(*value) == "" {
		return nil, true, nil
	}
	return value, clear, nil
}
