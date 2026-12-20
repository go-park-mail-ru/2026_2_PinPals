package grpc

import (
	pinv1 "2026_2_PinPals/gen/pin/v1"
	"2026_2_PinPals/pin_service/domain"
	"2026_2_PinPals/pkg/images"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Server) toProtoPin(pin domain.Pin) *pinv1.PinResponse {
	return &pinv1.PinResponse{
		PinId:       int32(pin.ID),
		CreatorId:   int32(pin.CreatorID),
		ImageUrl:    images.PublicURL(s.baseURL, pin.ImageURL),
		Name:        pin.Name,
		Description: copyString(pin.Description),
		CreatedAt:   timestamppb.New(pin.CreatedAt),
	}
}

func (s *Server) toProtoPinWithAuthor(pin domain.PinWithAuthor) *pinv1.PinResponse {
	response := s.toProtoPin(pin.Pin)
	if pin.Author.ID < 1 {
		return response
	}
	author := &pinv1.AuthorResponse{
		UserId:         int32(pin.Author.ID),
		Name:           pin.Author.Name,
		UserTag:        pin.Author.UserTag,
		FollowersCount: pin.Author.FollowersCount,
		IsSubscribed:   pin.Author.IsSubscribed,
	}
	if pin.Author.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *pin.Author.AvatarURL)
		author.AvatarUrl = &avatarURL
	}
	response.Author = author
	return response
}

func (s *Server) toProtoPinList(page domain.Page) *pinv1.PinListResponse {
	response := &pinv1.PinListResponse{Pins: make([]*pinv1.PinResponse, 0, len(page.Pins))}
	for _, pin := range page.Pins {
		response.Pins = append(response.Pins, s.toProtoPin(pin))
	}
	if page.NextCursor != nil {
		response.NextCursor = &pinv1.PinCursor{
			CreatedAt: timestamppb.New(page.NextCursor.CreatedAt),
			Id:        int32(page.NextCursor.ID),
		}
	}
	return response
}

func (s *Server) toProtoDesk(desk domain.Desk, pins []domain.Pin) *pinv1.DeskResponse {
	response := &pinv1.DeskResponse{
		DeskId:      int32(desk.ID),
		CreatorId:   int32(desk.CreatorID),
		Name:        desk.Name,
		Description: copyString(desk.Description),
		EntryStatus: int32(desk.EntryStatus),
		CreatedAt:   timestamppb.New(desk.CreatedAt),
	}
	if desk.AvatarImgURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *desk.AvatarImgURL)
		response.AvatarImgUrl = &avatarURL
	}
	if pins != nil {
		response.Pins = make([]*pinv1.PinResponse, 0, len(pins))
		for _, pin := range pins {
			response.Pins = append(response.Pins, s.toProtoPin(pin))
		}
	}
	return response
}

func (s *Server) toProtoDeskList(desks []domain.Desk) *pinv1.DeskListResponse {
	response := &pinv1.DeskListResponse{Desks: make([]*pinv1.DeskResponse, 0, len(desks))}
	for _, desk := range desks {
		card := s.toProtoDesk(desk, nil)
		card.PinsCount = &desk.PinsCount
		if card.AvatarImgUrl != nil && *card.AvatarImgUrl != "" {
			card.PreviewImages = append(card.PreviewImages, *card.AvatarImgUrl)
		}
		for _, image := range desk.PreviewImages {
			if len(card.PreviewImages) == 3 {
				break
			}
			url := images.PublicURL(s.baseURL, image)
			if card.AvatarImgUrl == nil || *card.AvatarImgUrl != url {
				card.PreviewImages = append(card.PreviewImages, url)
			}
		}
		response.Desks = append(response.Desks, card)
	}
	return response
}

func copyString(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func toProtoSearchPins(pins []domain.Pin, mapPin func(domain.Pin) *pinv1.PinResponse) *pinv1.SearchPinsResponse {
	response := &pinv1.SearchPinsResponse{Pins: make([]*pinv1.PinResponse, 0, len(pins))}
	for _, pin := range pins {
		response.Pins = append(response.Pins, mapPin(pin))
	}
	return response
}

func toProtoDeskPreview(pins []domain.Pin, mapPin func(domain.Pin) *pinv1.PinResponse) *pinv1.DeskPreviewResponse {
	response := &pinv1.DeskPreviewResponse{Pins: make([]*pinv1.PinResponse, 0, len(pins))}
	for _, pin := range pins {
		response.Pins = append(response.Pins, mapPin(pin))
	}
	return response
}
