package grpcmiddleware

import (
	"context"
	"net/http"
	"strings"

	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UserID(
	ctx context.Context,
	tokens *middleware.TokenManager,
	optional bool,
	csrf bool,
) (int, error) {
	request := requestFromMetadata(ctx)

	if csrf && hasAccessCookie(request) {
		csrfCookie, err := request.Cookie(middleware.CSRFTokenCookieName)

		if err != nil || csrfCookie.Value == "" {
			return 0, status.Error(
				codes.PermissionDenied,
				"отсутствует CSRF-токен",
			)
		}

		if !middleware.ValidCSRF(
			csrfCookie.Value,
			request.Header.Get(middleware.CSRFHeaderName),
		) {
			return 0, status.Error(
				codes.PermissionDenied,
				"неверный CSRF-токен",
			)
		}
	}

	token := middleware.TokenFromRequest(request)

	if token == "" {
		if optional {
			return 0, nil
		}

		return 0, status.Error(
			codes.Unauthenticated,
			"не авторизован",
		)
	}

	userID, err := tokens.Authenticate(ctx, token)

	if err != nil {
		if optional {
			return 0, nil
		}

		return 0, status.Error(
			codes.Unauthenticated,
			"не авторизован",
		)
	}

	return userID, nil
}

func AccessToken(ctx context.Context) string {
	return middleware.TokenFromRequest(requestFromMetadata(ctx))
}

func requestFromMetadata(ctx context.Context) *http.Request {
	request := &http.Request{
		Header: make(http.Header),
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return request
	}

	for _, cookie := range md.Get("cookie") {
		request.Header.Add("Cookie", cookie)
	}

	for _, authorization := range md.Get("authorization") {
		request.Header.Set("Authorization", authorization)
	}

	for _, csrf := range md.Get(
		strings.ToLower(middleware.CSRFHeaderName),
	) {
		request.Header.Set(middleware.CSRFHeaderName, csrf)
	}

	return request
}

func hasAccessCookie(request *http.Request) bool {
	_, err := request.Cookie(middleware.AccessTokenCookieName)
	return err == nil
}

func RequestIDUnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		_ *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		return handler(withRequestID(ctx), request)
	}
}

func RequestIDStreamServerInterceptor() grpc.StreamServerInterceptor {
	return func(
		server any,
		stream grpc.ServerStream,
		_ *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		return handler(
			server,
			&requestIDServerStream{
				ServerStream: stream,
				ctx:          withRequestID(stream.Context()),
			},
		)
	}
}

type requestIDServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *requestIDServerStream) Context() context.Context {
	return s.ctx
}

func withRequestID(ctx context.Context) context.Context {
	requestID := ""

	if incoming, ok := metadata.FromIncomingContext(ctx); ok {
		if values := incoming.Get("x-request-id"); len(values) > 0 {
			requestID = values[0]
		}
	}

	return middleware.RequestContext(
		ctx,
		middleware.RequestID(requestID),
	)
}
