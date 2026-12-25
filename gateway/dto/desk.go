package dto

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields desk.go

import (
	"encoding/json"
	"time"

	pinv1 "2026_2_PinPals/gen/pin/v1"
)

type CreateDeskHTTPRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	EntryStatus int16   `json:"entry_status"`
	FileData    string  `json:"file_data,omitempty"`
}

// An explicit JSON null clears fields, while omitted fields preserve them.
//
//easyjson:skip
type UpdateDeskHTTPRequest struct {
	Name             *string         `json:"name,omitempty"`
	Description      json.RawMessage `json:"description,omitempty"`
	ClearDescription bool            `json:"clear_description,omitempty"`
	EntryStatus      *int16          `json:"entry_status,omitempty"`
	RemoveAvatar     bool            `json:"remove_avatar,omitempty"`
	FileData         string          `json:"file_data,omitempty"`
}

type deskHTTP struct {
	PinsCount     *int64    `json:"pins_count,omitempty"`
	PreviewImages []string  `json:"preview_images,omitempty"`
	ID            int       `json:"desk_id"`
	CreatorID     int       `json:"creator_id"`
	Name          string    `json:"name"`
	Description   *string   `json:"description,omitempty"`
	AvatarImgURL  *string   `json:"avatar_img_url,omitempty"`
	EntryStatus   int16     `json:"entry_status"`
	CreatedAt     time.Time `json:"created_at"`
	Pins          []pinHTTP `json:"pins,omitempty"`
}

type deskListHTTP struct {
	Desks []deskHTTP `json:"desks"`
}

type deskPreviewHTTP struct {
	Pins []pinHTTP `json:"pins"`
}

func DeskToHTTP(value *pinv1.DeskResponse) deskHTTP {
	result := deskHTTP{PinsCount: value.PinsCount, PreviewImages: value.PreviewImages,
		ID:           int(value.GetDeskId()),
		CreatorID:    int(value.GetCreatorId()),
		Name:         value.GetName(),
		Description:  CloneString(value.Description),
		AvatarImgURL: CloneString(value.AvatarImgUrl),
		EntryStatus:  int16(value.GetEntryStatus()),
		CreatedAt:    timestampToTime(value.GetCreatedAt()),
	}
	if value.Pins != nil {
		result.Pins = make([]pinHTTP, 0, len(value.GetPins()))
		for _, pin := range value.GetPins() {
			result.Pins = append(result.Pins, PinToHTTP(pin))
		}
	}
	return result
}

func DeskListToHTTP(value *pinv1.DeskListResponse) deskListHTTP {
	result := deskListHTTP{Desks: make([]deskHTTP, 0, len(value.GetDesks()))}
	for _, desk := range value.GetDesks() {
		result.Desks = append(result.Desks, DeskToHTTP(desk))
	}
	return result
}

func DeskPreviewToHTTP(value *pinv1.DeskPreviewResponse) deskPreviewHTTP {
	result := deskPreviewHTTP{Pins: make([]pinHTTP, 0, len(value.GetPins()))}
	for _, pin := range value.GetPins() {
		result.Pins = append(result.Pins, PinToHTTP(pin))
	}
	return result
}
