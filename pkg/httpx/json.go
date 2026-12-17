package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/mailru/easyjson"
)

const MaxJSONBodySize int64 = 2 << 20 // 2 MiB

// DecodeJSON uses generated easyjson decoders where available while retaining
// strict top-level field validation and the legacy fallback for other payloads.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	contentType := r.Header.Get("Content-Type")
	if contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "application/json" {
			WriteError(w, http.StatusUnsupportedMediaType, "тип содержимого должен быть application/json")
			return errors.New("invalid content type")
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxJSONBodySize)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteError(w, http.StatusRequestEntityTooLarge, "тело запроса слишком большое")
		} else {
			WriteError(w, http.StatusBadRequest, "некорректный JSON")
		}
		return err
	}
	if err := UnmarshalObject(payload, dst); err != nil {
		WriteError(w, http.StatusBadRequest, "некорректный JSON")
		return err
	}
	return nil
}

// UnmarshalObject decodes one JSON object. Generated request codecs reject
// unknown fields directly, and the fallback preserves the same validation.
func UnmarshalObject(payload []byte, dst any) error {
	payload = bytes.TrimSpace(payload)
	if len(payload) == 0 || payload[0] != '{' {
		return errors.New("JSON object required")
	}
	if generated, ok := dst.(easyjson.Unmarshaler); ok {
		return easyjson.Unmarshal(payload, generated)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("extra JSON value")
	}
	return nil
}
