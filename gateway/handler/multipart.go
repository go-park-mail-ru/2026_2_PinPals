package handler

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"

	"2026_2_PinPals/pkg/images"
)

const maxFormBodySize = images.MaxUploadSize + (1 << 20)

func ReadMultipart(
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
			WriteError(w, http.StatusRequestEntityTooLarge, "размер запроса слишком велик")
		} else {
			WriteError(w, http.StatusBadRequest, "некорректная multipart-форма")
		}
		return nil, nil, false
	}
	if r.MultipartForm == nil {
		WriteError(w, http.StatusBadRequest, "некорректная multipart-форма")
		return nil, nil, false
	}
	values := make(map[string]string, len(r.MultipartForm.Value))
	for name, entries := range r.MultipartForm.Value {
		if !allowedValues[name] || len(entries) != 1 {
			MultipartDone(r)
			WriteError(w, http.StatusBadRequest, "некорректные поля формы")
			return nil, nil, false
		}
		values[name] = entries[0]
	}
	files := make(map[string]*multipart.FileHeader, len(r.MultipartForm.File))
	for name, entries := range r.MultipartForm.File {
		if !allowedFiles[name] || len(entries) != 1 {
			MultipartDone(r)
			WriteError(w, http.StatusBadRequest, "допускается только один файл в разрешённом поле")
			return nil, nil, false
		}
		if entries[0].Size > images.MaxUploadSize {
			MultipartDone(r)
			WriteError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
			return nil, nil, false
		}
		files[name] = entries[0]
	}
	if requiredFile != "" && files[requiredFile] == nil {
		MultipartDone(r)
		WriteError(w, http.StatusBadRequest, "необходимо приложить файл изображения")
		return nil, nil, false
	}
	return values, files, true
}

func ReadFileBytes(w http.ResponseWriter, header *multipart.FileHeader) ([]byte, bool) {
	if header == nil {
		return nil, true
	}
	if header.Size > images.MaxUploadSize {
		WriteError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	file, err := header.Open()
	if err != nil {
		WriteError(w, http.StatusBadRequest, "не удалось прочитать файл изображения")
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, images.MaxUploadSize+1))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "не удалось прочитать файл изображения")
		return nil, false
	}
	if int64(len(data)) > images.MaxUploadSize {
		WriteError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	return data, true
}

func DecodeBase64File(w http.ResponseWriter, encoded string) ([]byte, bool) {
	if encoded == "" {
		return nil, true
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "некорректное содержимое файла")
		return nil, false
	}
	if int64(len(data)) > images.MaxUploadSize {
		WriteError(w, http.StatusRequestEntityTooLarge, "размер изображения не должен превышать 10 МиБ")
		return nil, false
	}
	return data, true
}

func ParseBoolField(value string) (bool, bool) {
	parsed, err := strconv.ParseBool(value)
	return parsed, err == nil
}

func ParseFormInt(w http.ResponseWriter, value string, field string, bitSize int) (int64, bool) {
	parsed, err := strconv.ParseInt(value, 10, bitSize)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "некорректное значение "+field)
		return 0, false
	}
	return parsed, true
}

func MultipartDone(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

func StringPointer(value string) *string {
	return &value
}

func StrconvQuote(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
