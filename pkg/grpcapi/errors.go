package grpcapi

import (
	"encoding/json"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	ReasonValidation = "VALIDATION_ERROR"
	ReasonConflict   = "CONFLICT"
)

func NewValidationError(
	code codes.Code,
	message string,
	fields map[string]string,
) error {
	return newStructuredError(
		code,
		message,
		ReasonValidation,
		fields,
	)
}

func NewConflictError(
	message string,
	fields map[string]string,
) error {
	return newStructuredError(
		codes.AlreadyExists,
		message,
		ReasonConflict,
		fields,
	)
}

func newStructuredError(
	code codes.Code,
	message string,
	reason string,
	fields map[string]string,
) error {
	fieldsJSON, err := json.Marshal(fields)
	if err != nil {
		return status.Error(
			codes.Internal,
			"не удалось сформировать ошибку",
		)
	}

	st, err := status.New(code, message).WithDetails(
		&errdetails.ErrorInfo{
			Reason: reason,
			Domain: "pinpals",
			Metadata: map[string]string{
				"fields": string(fieldsJSON),
			},
		},
	)

	if err != nil {
		return status.Error(code, message)
	}

	return st.Err()
}
