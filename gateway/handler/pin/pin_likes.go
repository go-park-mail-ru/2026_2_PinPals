package pin

import (
	"context"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"
)

func (h *Handler) handlePinLike(w http.ResponseWriter, r *http.Request, rawPinID string) {
	pinID, valid := handler.ParseID(rawPinID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "invalid pin id")
		return
	}
	switch r.Method {
	case http.MethodPost:
		request := &pinv1.AddLikeRequest{PinId: int32(pinID)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.AddLikeRequest) (*pinv1.LikeStatsResponse, error) {
			return h.client.AddLike(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.LikeStatsToHTTP(response))
		}
	case http.MethodDelete:
		request := &pinv1.RemoveLikeRequest{PinId: int32(pinID)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.RemoveLikeRequest) (*pinv1.LikeStatsResponse, error) {
			return h.client.RemoveLike(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.LikeStatsToHTTP(response))
		}
	default:
		handler.MethodNotAllowed(w)
	}
}

func (h *Handler) handlePinLikeStats(w http.ResponseWriter, r *http.Request, rawPinID string) {
	pinID, valid := handler.ParseID(rawPinID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "invalid pin id")
		return
	}
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	request := &pinv1.GetLikeStatsRequest{PinId: int32(pinID)}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.GetLikeStatsRequest) (*pinv1.LikeStatsResponse, error) {
		return h.client.GetLikeStats(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.LikeStatsToHTTP(response))
	}
}
