package handler

import (
	"net/http"
	"strings"
)

// Routes maps the gateway's HTTP routes to handlers for each service.
type Routes struct {
	Auth        func(http.ResponseWriter, *http.Request, []string)
	Users       func(http.ResponseWriter, *http.Request, []string)
	Pins        func(http.ResponseWriter, *http.Request, []string)
	Desks       func(http.ResponseWriter, *http.Request, []string)
	Chats       func(http.ResponseWriter, *http.Request, []string)
	PublicDesks func(http.ResponseWriter, *http.Request, string)
	Image       func(http.ResponseWriter, *http.Request, string)
}

func (h Routes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/images/") {
		h.Image(w, r, strings.TrimPrefix(r.URL.Path, "/images/"))
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "v1" {
		WriteError(w, http.StatusNotFound, "маршрут не найден")
		return
	}
	switch parts[2] {
	case "auth":
		h.Auth(w, r, parts)
	case "users":
		if len(parts) == 5 && parts[4] == "desks" {
			h.PublicDesks(w, r, parts[3])
			return
		}
		h.Users(w, r, parts)
	case "pins":
		h.Pins(w, r, parts)
	case "desks":
		h.Desks(w, r, parts)
	case "chats":
		h.Chats(w, r, parts)
	default:
		WriteError(w, http.StatusNotFound, "сервис не найден")
	}
}
