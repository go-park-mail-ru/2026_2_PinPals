package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	maxJSONBodySize = 2 << 20
	maxFormBodySize = images.MaxUploadSize + (1 << 20)
)

func (h *Handler) rpcContext(
	r *http.Request,
) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(
		r.Context(),
		h.rpcTimeout,
	)

	return withRequestMetadata(ctx, r), cancel
}

func (h *Handler) streamContext(
	r *http.Request,
) (context.Context, func()) {
	ctx, cancel := context.WithCancel(
		r.Context(),
	)

	return withRequestMetadata(ctx, r), cancel
}

// Передаём данные авторизации и корреляции
// из HTTP-запроса во входящие gRPC metadata.
func withRequestMetadata(
	ctx context.Context,
	r *http.Request,
) context.Context {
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

	if requestID, ok := middleware.RequestIDFromContext(
		r.Context(),
	); ok {
		md.Set("x-request-id", requestID)
	}

	return metadata.NewOutgoingContext(ctx, md)
}

// Преобразуем обычную структуру или map в protobuf Struct.
func newPayload(value any) (*structpb.Struct, error) {
	if value == nil {
		return structpb.NewStruct(map[string]any{})
	}

	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	var normalized map[string]any

	if err := json.Unmarshal(data, &normalized); err != nil {
		return nil, err
	}

	return structpb.NewStruct(normalized)
}

func emptyPayload() *structpb.Struct {
	payload, _ := structpb.NewStruct(
		map[string]any{},
	)

	return payload
}

func readJSONMap(
	w http.ResponseWriter,
	r *http.Request,
) (map[string]any, bool) {
	mediaType, _, err := mime.ParseMediaType(
		r.Header.Get("Content-Type"),
	)

	if r.Header.Get("Content-Type") == "" {
		mediaType = "application/json"
	} else if err != nil {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"неподдерживаемый тип содержимого",
		)

		return nil, false
	}

	if mediaType != "application/json" {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"тип содержимого должен быть application/json",
		)

		return nil, false
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxJSONBodySize,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var payload map[string]any

	if err := decoder.Decode(&payload); err != nil {
		writeDecodeError(w, err)
		return nil, false
	}

	if payload == nil {
		writeError(
			w,
			http.StatusBadRequest,
			"ожидался JSON-объект",
		)

		return nil, false
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(
			w,
			http.StatusBadRequest,
			"тело запроса должно содержать один JSON-объект",
		)

		return nil, false
	}

	return payload, true
}

func parseRequestMediaType(
	w http.ResponseWriter,
	r *http.Request,
) (string, bool) {
	contentType := r.Header.Get("Content-Type")

	if contentType == "" {
		return "application/json", true
	}

	mediaType, _, err := mime.ParseMediaType(contentType)

	if err != nil {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"неподдерживаемый тип содержимого",
		)

		return "", false
	}

	if mediaType != "application/json" &&
		mediaType != "multipart/form-data" {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"поддерживаются JSON и multipart/form-data",
		)

		return "", false
	}

	return mediaType, true
}

// Разбираем multipart с явным списком разрешённых полей.
func readMultipart(
	w http.ResponseWriter,
	r *http.Request,
	allowedValues map[string]bool,
	allowedFiles map[string]bool,
	requiredFile string,
) (
	map[string]string,
	map[string]*multipart.FileHeader,
	bool,
) {
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxFormBodySize,
	)

	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError

		if errors.As(err, &maxErr) {
			writeError(
				w,
				http.StatusRequestEntityTooLarge,
				"размер запроса слишком велик",
			)
		} else {
			writeError(
				w,
				http.StatusBadRequest,
				"некорректная multipart-форма",
			)
		}

		return nil, nil, false
	}

	if r.MultipartForm == nil {
		writeError(
			w,
			http.StatusBadRequest,
			"некорректная multipart-форма",
		)

		return nil, nil, false
	}

	values := make(
		map[string]string,
		len(r.MultipartForm.Value),
	)

	for name, entries := range r.MultipartForm.Value {
		if !allowedValues[name] || len(entries) != 1 {
			r.MultipartForm.RemoveAll()

			writeError(
				w,
				http.StatusBadRequest,
				"некорректные поля формы",
			)

			return nil, nil, false
		}

		values[name] = entries[0]
	}

	files := make(
		map[string]*multipart.FileHeader,
		len(r.MultipartForm.File),
	)

	for name, entries := range r.MultipartForm.File {
		if !allowedFiles[name] || len(entries) != 1 {
			r.MultipartForm.RemoveAll()

			writeError(
				w,
				http.StatusBadRequest,
				"допускается только один файл в разрешённом поле",
			)

			return nil, nil, false
		}

		if entries[0].Size > images.MaxUploadSize {
			r.MultipartForm.RemoveAll()

			writeError(
				w,
				http.StatusRequestEntityTooLarge,
				"размер изображения не должен превышать 10 МиБ",
			)

			return nil, nil, false
		}

		files[name] = entries[0]
	}

	if requiredFile != "" && files[requiredFile] == nil {
		r.MultipartForm.RemoveAll()

		writeError(
			w,
			http.StatusBadRequest,
			"необходимо приложить файл изображения",
		)

		return nil, nil, false
	}

	return values, files, true
}

func readFileBase64(
	w http.ResponseWriter,
	header *multipart.FileHeader,
) (string, bool) {
	if header == nil {
		return "", true
	}

	if header.Size > images.MaxUploadSize {
		writeError(
			w,
			http.StatusRequestEntityTooLarge,
			"размер изображения не должен превышать 10 МиБ",
		)

		return "", false
	}

	file, err := header.Open()

	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"не удалось прочитать файл изображения",
		)

		return "", false
	}

	defer file.Close()

	data, err := io.ReadAll(
		io.LimitReader(
			file,
			images.MaxUploadSize+1,
		),
	)

	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"не удалось прочитать файл изображения",
		)

		return "", false
	}

	if int64(len(data)) > images.MaxUploadSize {
		writeError(
			w,
			http.StatusRequestEntityTooLarge,
			"размер изображения не должен превышать 10 МиБ",
		)

		return "", false
	}

	return base64.StdEncoding.EncodeToString(data), true
}

func writeDecodeError(
	w http.ResponseWriter,
	err error,
) {
	var maxErr *http.MaxBytesError

	if errors.As(err, &maxErr) {
		writeError(
			w,
			http.StatusRequestEntityTooLarge,
			"тело запроса слишком большое",
		)

		return
	}

	writeError(
		w,
		http.StatusBadRequest,
		"некорректный JSON",
	)
}

func parseID(value string) (int, bool) {
	id, err := strconv.Atoi(value)

	return id, err == nil && id > 0
}

func parseSearchQuery(
	r *http.Request,
) (map[string]any, bool) {
	query := strings.TrimSpace(
		r.URL.Query().Get("q"),
	)

	limit := 20
	offset := 0

	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)

		if err != nil {
			return nil, false
		}

		limit = parsed
	}

	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)

		if err != nil {
			return nil, false
		}

		offset = parsed
	}

	if query == "" ||
		len([]rune(query)) > 100 ||
		limit < 1 ||
		limit > 100 ||
		offset < 0 {
		return nil, false
	}

	return map[string]any{
		"q":      query,
		"limit":  limit,
		"offset": offset,
	}, true
}

func parseBoolField(value string) (bool, bool) {
	parsed, err := strconv.ParseBool(value)

	return parsed, err == nil
}

func setFormText(
	target map[string]any,
	values map[string]string,
	field string,
) {
	if value, exists := values[field]; exists {
		target[field] = value
	}
}

func parseFormInt(
	w http.ResponseWriter,
	value string,
	field string,
	bitSize int,
) (int64, bool) {
	parsed, err := strconv.ParseInt(
		value,
		10,
		bitSize,
	)

	if err != nil {
		writeError(
			w,
			http.StatusBadRequest,
			"некорректное значение "+field,
		)

		return 0, false
	}

	return parsed, true
}

func multipartDone(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}
