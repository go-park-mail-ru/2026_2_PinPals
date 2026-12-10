package pin

import (
	"context"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"
)

func (h *Handler) listOwnDesks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	request := &pinv1.ListOwnDesksRequest{}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.ListOwnDesksRequest) (*pinv1.DeskListResponse, error) {
		return h.client.ListOwnDesks(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.DeskListToHTTP(response))
	}
}

func (h *Handler) searchDesks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	query, limit, offset, valid := handler.ParseSearchQuery(r)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "invalid search parameters")
		return
	}
	request := &pinv1.SearchDesksRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.SearchDesksRequest) (*pinv1.DeskListResponse, error) {
		return h.client.SearchDesks(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.DeskListToHTTP(response))
	}
}

func (h *Handler) ServePublicDesks(w http.ResponseWriter, r *http.Request, rawUserID string) {
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	userID, valid := handler.ParseID(rawUserID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}
	request := &pinv1.ListPublicDesksRequest{UserId: int32(userID)}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.ListPublicDesksRequest) (*pinv1.DeskListResponse, error) {
		return h.client.ListPublicDesks(ctx, value)
	})
	if ok {
		handler.WriteJSON(w, http.StatusOK, dto.DeskListToHTTP(response))
	}
}
