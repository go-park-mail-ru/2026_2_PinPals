package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/metadata"
)

const (
	maxJSONBodySize = 2 << 20
	maxFormBodySize = images.MaxUploadSize + (1 << 20)
)

func (h *Handler) rpcContext(r *http.Request) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(r.Context(), h.rpcTimeout)
	return withRequestMetadata(ctx, r), cancel
}

func (h *Handler) streamContext(r *http.Request) (context.Context, func()) {
	ctx, cancel := context.WithCancel(r.Context())
	return withRequestMetadata(ctx, r), cancel
}

func withRequestMetadata(ctx context.Context, r *http.Request) context.Context {
	md := metadata.MD{}
	if cookie := r.Header.Get("Cookie"); cookie != "" {
		md.Set("cookie", cookie)
	}
	if authorization := r.Header.Get("Authorization"); authorization != "" {
		md.Set("authorization", authorization)
	}
	if csrf := r.Header.Get("X-CSRF-Token"); csrf != "" {
		md.Set("x-csrf-token", csrf)
	}
	if requestID, ok := middleware.RequestIDFromContext(r.Context()); ok {
		md.Set("x-request-id", requestID)
	}
	return metadata.NewOutgoingContext(ctx, md)
}

func readJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var result T
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Header.Get("Content-Type") == "" {
		mediaType = "application/json"
	} else if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "неподдерживаемый тип содержимого")
		return result, false
	}
	if mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "тип содержимого должен быть application/json")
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
		writeError(w, http.StatusBadRequest, "ожидался JSON-объект")
		return result, false
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "тело запроса должно содержать один JSON-объект")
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

func parseRequestMediaType(w http.ResponseWriter, r *http.Request) (string, bool) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return "application/json", true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "неподдерживаемый тип содержимого")
		return "", false
	}
	if mediaType != "application/json" && mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "поддерживаются JSON и multipart/form-data")
		return "", false
	}
	return mediaType, true
}

func readMultipart(
	w http.ResponseWriter,
	r *http.Request,
	allowedValues map[string]bool,
	allowedFiles map[string]bool,
	requiredFile string,
) (map[string]string, map[string]*multipart.FileHeader, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodySize)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "размер запроса слишком велик")
		} else {
			writeError(w, http.StatusBadRequest, "некорректная multipart-форма")
		}
		return nil, nil, false
	}
	if r.MultipartForm == nil {
		writeError(w, http.StatusBadRequest, "некорректная multipart-форма")
		return nil, nil, false
	}
	values := make(map[string]string, len(r.MultipartForm.Value))
	for name, entries := range r.MultipartForm.Value {
		if !allowedValues[name] || len(entries) != 1 {
			multipartDone(r)
			writeError(w, http.StatusBadRequest, "некорректные поля формы")
			return nil, nil, false
		}
		values[name] = entries[0]
	}
	files := make(map[string]*multipart.FileHeader, len(r.MultipartForm.File))
	for name, entries := range r.MultipartForm.File {
		if !allowedFiles[name] || len(entries) != 1 {
			multipartDone(r)
			writeError(w, http.StatusBadRequest, "допускается только один файл в разрешённом поле")
			return nil, nil, false
		}
		if entries[0].Size > images.MaxUploadSize {
			multipartDone(r)
			writeError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
			return nil, nil, false
		}
		files[name] = entries[0]
	}
	if requiredFile != "" && files[requiredFile] == nil {
		multipartDone(r)
		writeError(w, http.StatusBadRequest, "необходимо приложить файл изображения")
		return nil, nil, false
	}
	return values, files, true
}

func readFileBytes(w http.ResponseWriter, header *multipart.FileHeader) ([]byte, bool) {
	if header == nil {
		return nil, true
	}
	if header.Size > images.MaxUploadSize {
		writeError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	file, err := header.Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать файл изображения")
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, images.MaxUploadSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать файл изображения")
		return nil, false
	}
	if int64(len(data)) > images.MaxUploadSize {
		writeError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	return data, true
}

func decodeBase64File(w http.ResponseWriter, encoded string) ([]byte, bool) {
	if encoded == "" {
		return nil, true
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректное содержимое файла")
		return nil, false
	}
	if int64(len(data)) > images.MaxUploadSize {
		writeError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	return data, true
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "тело запроса слишком большое")
		return
	}
	writeError(w, http.StatusBadRequest, "некорректный JSON")
}

func parseID(value string) (int, bool) {
	id, err := strconv.Atoi(value)
	return id, err == nil && id > 0 && int64(id) <= math.MaxInt32
}

func parseSearchQuery(r *http.Request) (string, int, int, bool) {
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

func parseBoolField(value string) (bool, bool) {
	parsed, err := strconv.ParseBool(value)
	return parsed, err == nil
}

func parseFormInt(w http.ResponseWriter, value string, field string, bitSize int) (int64, bool) {
	parsed, err := strconv.ParseInt(value, 10, bitSize)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректное значение "+field)
		return 0, false
	}
	return parsed, true
}

func multipartDone(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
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

func parseUpdateNullableString(raw json.RawMessage) (*string, bool, error) {
	value, clear, err := parseNullableString(raw)
	if err != nil {
		return nil, false, err
	}
	if value != nil && strings.TrimSpace(*value) == "" {
		return nil, true, nil
	}
	return value, clear, nil
}
