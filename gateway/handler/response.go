package handler

import (
	"2026_2_PinPals/pkg/httpx"
	"net/http"
)

func WriteJSON(w http.ResponseWriter, statusCode int, value any) {
	httpx.WriteJSON(w, statusCode, value)
}

func WriteError(w http.ResponseWriter, statusCode int, message string) {
	httpx.WriteError(w, statusCode, message)
}

func MethodNotAllowed(w http.ResponseWriter) {
	WriteError(w, http.StatusMethodNotAllowed, "метод не поддерживается")
}
