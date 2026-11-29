package gateway

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"2026_2_PinPals/pkg/grpcbridge"

	proxyv1 "2026_2_PinPals/gen/proxy/v1"
)

type Handler struct {
	auth proxyv1.HTTPProxyClient
	pin  proxyv1.HTTPProxyClient
	user proxyv1.HTTPProxyClient
}

func NewHandler(
	auth proxyv1.HTTPProxyClient,
	pin proxyv1.HTTPProxyClient,
	user proxyv1.HTTPProxyClient,
) *Handler {
	return &Handler{
		auth: auth,
		pin:  pin,
		user: user,
	}
}

func (h *Handler) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	}

	client := h.route(r.URL.Path)

	if client == nil {
		http.Error(
			w,
			"service not found",
			http.StatusNotFound,
		)
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		grpcbridge.MaxBodySize,
	)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(
			w,
			"invalid request body",
			http.StatusRequestEntityTooLarge,
		)
		return
	}

	req := &proxyv1.HTTPRequest{
		Method:   r.Method,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
		Body:     body,
	}

	for name, values := range r.Header {
		if isHopByHop(name) {
			continue
		}

		for _, value := range values {
			req.Headers = append(
				req.Headers,
				&proxyv1.HTTPHeader{
					Name:  name,
					Value: value,
				},
			)
		}
	}

	ctx, cancel := context.WithTimeout(
		r.Context(),
		30*time.Second,
	)
	defer cancel()

	resp, err := client.Forward(ctx, req)
	if err != nil {
		http.Error(
			w,
			"upstream service unavailable",
			http.StatusBadGateway,
		)
		return
	}

	if resp.StatusCode < 100 || resp.StatusCode > 599 {
		http.Error(
			w,
			"invalid upstream response",
			http.StatusBadGateway,
		)
		return
	}

	for _, header := range resp.Headers {
		if header == nil || isHopByHop(header.Name) {
			continue
		}

		w.Header().Add(
			header.Name,
			header.Value,
		)
	}

	w.WriteHeader(int(resp.StatusCode))

	_, _ = w.Write(resp.Body)
}

func (h *Handler) route(
	path string,
) proxyv1.HTTPProxyClient {

	switch {
	case strings.HasPrefix(
		path,
		"/api/v1/auth/",
	):
		return h.auth

	case path == "/api/v1/users" ||
		strings.HasPrefix(path, "/api/v1/users/"):
		return h.user

	case strings.HasPrefix(path, "/api/v1/pins/"),
		strings.HasPrefix(path, "/api/v1/desks/"),
		strings.HasPrefix(path, "/images/"):
		return h.pin

	default:
		return nil
	}
}

func isHopByHop(name string) bool {
	switch strings.ToLower(name) {
	case "connection",
		"keep-alive",
		"proxy-authenticate",
		"proxy-authorization",
		"te",
		"trailer",
		"transfer-encoding",
		"upgrade":
		return true
	default:
		return false
	}
}
