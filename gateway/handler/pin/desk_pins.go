package pin

import (
	"context"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) handleDeskPreview(w http.ResponseWriter, r *http.Request, rawDeskID string) {
	deskID, valid := handler.ParseID(rawDeskID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор доски")
		return
	}
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	request := &pinv1.GetDeskPreviewRequest{DeskId: int32(deskID)}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.GetDeskPreviewRequest) (*pinv1.DeskPreviewResponse, error) {
		return h.client.GetDeskPreview(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.DeskPreviewToHTTP(response))
	}
}

func (h *Handler) handleDeskPins(w http.ResponseWriter, r *http.Request, rawDeskID, rawPinID string) {
	deskID, deskOK := handler.ParseID(rawDeskID)
	pinID, pinOK := handler.ParseID(rawPinID)
	if !deskOK || !pinOK {
		handler.WriteError(w, http.StatusBadRequest, "некорректные идентификаторы доски и пина")
		return
	}
	switch r.Method {
	case http.MethodPost:
		request := &pinv1.AddPinToDeskRequest{DeskId: int32(deskID), PinId: int32(pinID)}
		_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.AddPinToDeskRequest) (*emptypb.Empty, error) {
			return h.client.AddPinToDesk(ctx, value)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}
	case http.MethodDelete:
		request := &pinv1.RemovePinFromDeskRequest{DeskId: int32(deskID), PinId: int32(pinID)}
		_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.RemovePinFromDeskRequest) (*emptypb.Empty, error) {
			return h.client.RemovePinFromDesk(ctx, value)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		handler.MethodNotAllowed(w)
	}
}
