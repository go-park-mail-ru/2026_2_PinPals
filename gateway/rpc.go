package gateway

import (
	"context"
	"encoding/json"
	"net/http"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) call(
	w http.ResponseWriter,
	r *http.Request,
	invoke func(context.Context) (*structpb.Struct, error),
) (*structpb.Struct, bool) {
	ctx, cancel := h.rpcContext(r)
	defer cancel()

	response, err := invoke(ctx)
	if err != nil {
		h.writeGRPCError(w, r, err)
		return nil, false
	}

	return response, true
}

func (h *Handler) writeGRPCError(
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
		h.logger.ErrorContext(
			r.Context(),
			"gRPC service request failed",
			"path", r.URL.Path,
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
					h.logger.ErrorContext(
						r.Context(),
						"failed to decode gRPC error details",
						"error", err,
					)
					break
				}
			}

			if info.Reason == "VALIDATION_ERROR" {
				writeJSON(
					w,
					statusCode,
					map[string]any{
						"error":  message,
						"fields": fields,
					},
				)
				return
			}

			writeJSON(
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

	// Обычные ошибки продолжают возвращаться как раньше.
	writeError(w, statusCode, message)
}

func writeRPCJSON(w http.ResponseWriter, statusCode int, response *structpb.Struct) {
	if response == nil {
		writeJSON(w, statusCode, map[string]any{})
		return
	}

	writeJSON(w, statusCode, response.AsMap())
}

func writeRPCItems(w http.ResponseWriter, statusCode int, response *structpb.Struct) {
	if response == nil {
		writeJSON(w, statusCode, []any{})
		return
	}

	items, exists := response.AsMap()["items"]
	if !exists || items == nil {
		items = []any{}
	}

	writeJSON(w, statusCode, items)
}

func writeJSON(w http.ResponseWriter, statusCode int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сформировать ответ")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)

	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]string{
		"error": message,
	})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "метод не поддерживается")
}
