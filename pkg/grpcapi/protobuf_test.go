package grpcapi

import (
	"testing"

	pinv1 "2026_2_PinPals/gen/pin/v1"
	userv1 "2026_2_PinPals/gen/user/v1"

	"google.golang.org/protobuf/types/known/structpb"
)

func TestStructToProtoConvertsExplicitDescriptionClear(t *testing.T) {
	payload, err := structpb.NewStruct(map[string]any{
		"description": nil,
	})
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}

	request := new(userv1.UpdateMeRequest)
	if err := StructToProto(payload, request); err != nil {
		t.Fatalf("StructToProto() error = %v", err)
	}

	if !request.GetClearDescription() {
		t.Fatal("clear_description = false, want true")
	}
	if request.GetDescription() != nil {
		t.Fatal("description must be absent when it is explicitly cleared")
	}
}

func TestRequestToStructPreservesUserClearDescriptionFlag(t *testing.T) {
	request := &userv1.UpdateMeRequest{
		ClearDescription: true,
	}

	payload, err := RequestToStruct(request)
	if err != nil {
		t.Fatalf("RequestToStruct() error = %v", err)
	}

	fields := payload.AsMap()
	if fields["clear_description"] != true {
		t.Fatalf("clear_description = %#v, want true", fields["clear_description"])
	}
	if _, exists := fields["description"]; exists {
		t.Fatal("description must remain absent for the user-service DTO")
	}
}

func TestRequestToStructWithDescriptionNullRestoresPinPatchRepresentation(t *testing.T) {
	request := &pinv1.UpdatePinRequest{
		PinId:            7,
		ClearDescription: true,
	}

	payload, err := RequestToStructWithDescriptionNull(request)
	if err != nil {
		t.Fatalf("RequestToStructWithDescriptionNull() error = %v", err)
	}

	fields := payload.AsMap()
	if _, exists := fields["clear_description"]; exists {
		t.Fatal("legacy pin request must not contain clear_description")
	}
	if value, exists := fields["description"]; !exists || value != nil {
		t.Fatalf("description = %#v, present = %v; want explicit null", value, exists)
	}
}

func TestResponseConversionPreservesFalseAndZero(t *testing.T) {
	legacyResponse, err := structpb.NewStruct(map[string]any{
		"followers_count": float64(0),
		"is_subscribed":   false,
	})
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}

	response := new(userv1.PublicUserResponse)
	if err := ResponseToProto(legacyResponse, response); err != nil {
		t.Fatalf("ResponseToProto() error = %v", err)
	}

	if response.GetFollowersCount() != 0 {
		t.Fatalf("followers_count = %d, want 0", response.GetFollowersCount())
	}
	if response.GetIsSubscribed() {
		t.Fatal("is_subscribed = true, want false")
	}

	httpResponse, err := ProtoToStruct(response)
	if err != nil {
		t.Fatalf("ProtoToStruct() error = %v", err)
	}
	fields := httpResponse.AsMap()
	if fields["followers_count"] != float64(0) {
		t.Fatalf("HTTP followers_count = %#v, want 0", fields["followers_count"])
	}
	if fields["is_subscribed"] != false {
		t.Fatalf("HTTP is_subscribed = %#v, want false", fields["is_subscribed"])
	}
}

func TestProtoToStructKeepsEmptyCollections(t *testing.T) {
	response, err := ProtoToStruct(&userv1.SearchUsersResponse{})
	if err != nil {
		t.Fatalf("ProtoToStruct() error = %v", err)
	}

	users, exists := response.AsMap()["users"]
	if !exists {
		t.Fatal("users field is missing; want an empty array")
	}
	if values, ok := users.([]any); !ok || len(values) != 0 {
		t.Fatalf("users = %#v, want an empty array", users)
	}
}

func TestStructToProtoRejectsUnknownFields(t *testing.T) {
	payload, err := structpb.NewStruct(map[string]any{
		"user_id":    float64(42),
		"unexpected": "value",
	})
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}

	request := new(userv1.GetUserRequest)
	if err := StructToProto(payload, request); err == nil {
		t.Fatal("StructToProto() must reject fields outside the protobuf contract")
	}
}

func TestProtoToStructNormalizesNestedInt64Fields(t *testing.T) {
	response := &pinv1.DeskCollectionResponse{
		Desks: []*pinv1.DeskResponse{{
			Pins: []*pinv1.PinResponse{{
				Author: &pinv1.PinAuthor{FollowersCount: 12345},
			}},
		}},
	}

	converted, err := ProtoToStruct(response)
	if err != nil {
		t.Fatalf("ProtoToStruct() error = %v", err)
	}

	desks := converted.AsMap()["desks"].([]any)
	pins := desks[0].(map[string]any)["pins"].([]any)
	author := pins[0].(map[string]any)["author"].(map[string]any)
	if author["followers_count"] != float64(12345) {
		t.Fatalf("nested followers_count = %#v, want 12345", author["followers_count"])
	}
}
