package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const rpcTimeout = 30 * time.Second

// RPC handles gRPC calls and translates their errors for HTTP handlers.
type RPC struct {
	Logger *slog.Logger
}

func CallRPC[Request any, Response any](
	rpc RPC,
	w http.ResponseWriter,
	r *http.Request,
	request *Request,
	invoke func(context.Context, *Request) (*Response, error),
) (*Response, bool) {
	ctx, cancel := rpcContext(r)
	defer cancel()
	response, err := invoke(ctx, request)
	if err != nil {
		rpc.WriteGRPCError(w, r, err)
		return nil, false
	}
	return response, true
}

func (rpc RPC) WriteGRPCError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	st := status.Convert(err)

	code := st.Code()
	message := st.Message()

	if message == "" || message == "unknown error" {
		message = "не удалось выполнить запрос"
	}

	statusCode := http.StatusBadGateway

	switch code {
	case codes.InvalidArgument:
		statusCode = http.StatusBadRequest

	case codes.Unauthenticated:
		statusCode = http.StatusUnauthorized

	case codes.PermissionDenied:
		statusCode = http.StatusForbidden

	case codes.NotFound:
		statusCode = http.StatusNotFound

	case codes.AlreadyExists,
		codes.FailedPrecondition,
		codes.Aborted:
		statusCode = http.StatusConflict

	case codes.ResourceExhausted:
		statusCode = http.StatusRequestEntityTooLarge

	case codes.Internal,
		codes.DataLoss:
		statusCode = http.StatusInternalServerError

	case codes.DeadlineExceeded:
		statusCode = http.StatusGatewayTimeout

	case codes.Unavailable,
		codes.Unknown:
		statusCode = http.StatusBadGateway
	}

	if code == codes.Internal ||
		code == codes.Unavailable ||
		code == codes.Unknown {
		rpc.Logger.ErrorContext(
			r.Context(),
			"gRPC service request failed",
			"path", middleware.LogPath(r.URL.Path),
			"code", code.String(),
			"error", err,
		)
	}

	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}

		switch info.Reason {
		case "VALIDATION_ERROR", "CONFLICT":
			fieldsJSON := info.Metadata["fields"]

			fields := make(map[string]string)

			if fieldsJSON != "" {
				if err := json.Unmarshal(
					[]byte(fieldsJSON),
					&fields,
				); err != nil {
					rpc.Logger.ErrorContext(
						r.Context(),
						"failed to decode gRPC error details",
						"error", err,
					)
					break
				}
			}

			if info.Reason == "VALIDATION_ERROR" {
				WriteJSON(
					w,
					statusCode,
					map[string]any{
						"error":  message,
						"fields": fields,
					},
				)
				return
			}

			WriteJSON(
				w,
				statusCode,
				map[string]any{
					"error":  "конфликт",
					"fields": fields,
				},
			)
			return
		}
	}

	WriteError(w, statusCode, message)
}

func rpcContext(r *http.Request) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(r.Context(), rpcTimeout)
	return withRequestMetadata(ctx, r), cancel
}

func StreamContext(r *http.Request) (context.Context, func()) {
	ctx, cancel := context.WithCancel(r.Context())
	return withRequestMetadata(ctx, r), cancel
}

func withRequestMetadata(ctx context.Context, r *http.Request) context.Context {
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
	if requestID, ok := middleware.RequestIDFromContext(r.Context()); ok {
		md.Set("x-request-id", requestID)
	}
	return metadata.NewOutgoingContext(ctx, md)
}
