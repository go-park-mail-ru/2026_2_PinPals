package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/mailru/easyjson"
)

//go:generate go run github.com/mailru/easyjson/easyjson -all response.go

type errorResponse struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	body, err := Marshal(payload)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":"не удалось сформировать ответ"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func Marshal(payload any) ([]byte, error) {
	if generated, ok := payload.(easyjson.Marshaler); ok {
		return easyjson.Marshal(generated)
	}
	return json.Marshal(payload)
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, errorResponse{Error: message})
}

func WriteValidationError(w http.ResponseWriter, status int, fields map[string]string) {
	WriteJSON(w, status, errorResponse{Error: "ошибка_валидации", Fields: fields})
}
