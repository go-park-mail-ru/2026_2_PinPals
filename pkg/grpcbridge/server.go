package grpcbridge

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"

	proxyv1 "2026_2_PinPals/gen/proxy/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const MaxBodySize = 12 << 20
const MaxGRPCMessageSize = 16 << 20

type Server struct {
	proxyv1.UnimplementedHTTPProxyServer

	handler http.Handler
}

func NewServer(handler http.Handler) *Server {
	return &Server{
		handler: handler,
	}
}

func (s *Server) Forward(
	ctx context.Context,
	req *proxyv1.HTTPRequest,
) (*proxyv1.HTTPResponse, error) {

	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request is required",
		)
	}

	if s.handler == nil {
		return nil, status.Error(
			codes.Internal,
			"HTTP handler is not configured",
		)
	}

	if len(req.Body) > MaxBodySize {
		return nil, status.Error(
			codes.ResourceExhausted,
			"request body is too large",
		)
	}

	if !strings.HasPrefix(req.Path, "/") ||
		strings.HasPrefix(req.Path, "//") {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid request path",
		)
	}

	httpReq := httptest.NewRequest(
		req.Method,
		req.Path,
		bytes.NewReader(req.Body),
	).WithContext(ctx)

	httpReq.URL.RawQuery = req.RawQuery

	for _, header := range req.Headers {
		if header == nil {
			continue
		}

		httpReq.Header.Add(
			header.Name,
			header.Value,
		)
	}

	recorder := httptest.NewRecorder()

	s.handler.ServeHTTP(recorder, httpReq)

	result := recorder.Result()
	defer result.Body.Close()

	response := &proxyv1.HTTPResponse{
		StatusCode: int32(result.StatusCode),
		Body:       recorder.Body.Bytes(),
	}

	for name, values := range result.Header {
		for _, value := range values {
			response.Headers = append(
				response.Headers,
				&proxyv1.HTTPHeader{
					Name:  name,
					Value: value,
				},
			)
		}
	}

	return response, nil
}
