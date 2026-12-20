package websocket

import (
	"net/http"
	"net/url"
	"strings"
)

func OriginCheck(origins []string) func(*http.Request) bool {
	return func(r *http.Request) bool {
		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		if origin == "" {
			return true
		}
		for _, allowed := range origins {
			if origin == strings.TrimRight(allowed, "/") {
				return true
			}
		}
		parsed, err := url.Parse(origin)
		return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, r.Host)
	}
}
