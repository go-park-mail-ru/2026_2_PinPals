package grpcapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var ErrInvalidPayload = errors.New("invalid RPC payload")

// DecodeProto преобразует типизированное protobuf-сообщение
// во внутреннюю Go-структуру use case / delivery.
func DecodeProto(
	request proto.Message,
	target any,
) error {
	if request == nil || target == nil {
		return ErrInvalidPayload
	}

	marshalOptions := protojson.MarshalOptions{
		UseProtoNames: true,
	}

	data, err := marshalOptions.Marshal(request)
	if err != nil {
		return fmt.Errorf("marshal protobuf request: %w", err)
	}

	decoder := json.NewDecoder(
		bytes.NewReader(data),
	)

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return errors.Join(
			ErrInvalidPayload,
			err,
		)
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalidPayload
	}

	return nil
}

// EncodeAs преобразует внутреннюю структуру ответа
// в конкретное protobuf-сообщение.
func EncodeAs[T proto.Message](
	value any,
	target T,
) (T, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return target, fmt.Errorf(
			"marshal RPC response: %w",
			err,
		)
	}

	unmarshalOptions := protojson.UnmarshalOptions{
		DiscardUnknown: false,
	}

	if err := unmarshalOptions.Unmarshal(data, target); err != nil {
		return target, fmt.Errorf(
			"encode protobuf response: %w",
			err,
		)
	}

	return target, nil
}
