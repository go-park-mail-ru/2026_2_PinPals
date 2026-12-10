package pin

import (
	"context"
	"math"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *Handler) handlePinFeed(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		query, limit, offset, valid := handler.ParseSearchQuery(r)
		if !valid {
			handler.WriteError(w, http.StatusBadRequest, "invalid search parameters")
			return
		}
		request := &pinv1.SearchPinsRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.SearchPinsRequest) (*pinv1.SearchPinsResponse, error) {
			return h.client.SearchPins(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.PinSearchToHTTP(response))
		}
	case http.MethodPost:
		body, ok := handler.ReadJSON[dto.ListPinsHTTPRequest](w, r)
		if !ok {
			return
		}
		request := &pinv1.ListPinsRequest{}
		if body.Limit != nil {
			if *body.Limit < 1 || *body.Limit > 100 {
				handler.WriteError(w, http.StatusBadRequest, "invalid pagination")
				return
			}
			limit := int32(*body.Limit)
			request.Limit = &limit
		}
		if body.Cursor != nil {
			if body.Cursor.ID < 1 || int64(body.Cursor.ID) > math.MaxInt32 || body.Cursor.CreatedAt.IsZero() {
				handler.WriteError(w, http.StatusBadRequest, "invalid pagination")
				return
			}
			request.Cursor = &pinv1.PinCursor{CreatedAt: timestamppb.New(body.Cursor.CreatedAt), Id: int32(body.Cursor.ID)}
		}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.ListPinsRequest) (*pinv1.PinListResponse, error) {
			return h.client.ListPins(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.PinListToHTTP(response))
		}
	default:
		handler.MethodNotAllowed(w)
	}
}
