package grpcapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
)

var ErrInvalidPayload = errors.New("invalid RPC payload")

func Decode(payload *structpb.Struct, target any) error {
	if payload == nil || target == nil {
		return ErrInvalidPayload
	}

	data, err := json.Marshal(payload.AsMap())
	if err != nil {
		return fmt.Errorf("marshal RPC payload: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return errors.Join(ErrInvalidPayload, err)
	}

	return nil
}

func Encode(value any) (*structpb.Struct, error) {
	if value == nil {
		return structpb.NewStruct(map[string]any{})
	}

	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal RPC response: %w", err)
	}

	var result any

	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode RPC response: %w", err)
	}

	if object, ok := result.(map[string]any); ok {
		return structpb.NewStruct(object)
	}

	return structpb.NewStruct(map[string]any{
		"items": result,
	})
}

func String(payload *structpb.Struct, key string) string {
	if payload == nil {
		return ""
	}

	value, _ := payload.AsMap()[key].(string)
	return value
}

func Int(payload *structpb.Struct, key string) int {
	if payload == nil {
		return 0
	}

	value, ok := payload.AsMap()[key].(float64)
	if !ok {
		return 0
	}

	return int(value)
}

func Bool(payload *structpb.Struct, key string) bool {
	if payload == nil {
		return false
	}

	value, _ := payload.AsMap()[key].(bool)
	return value
}

func Struct(fields map[string]any) (*structpb.Struct, error) {
	return structpb.NewStruct(fields)
}
