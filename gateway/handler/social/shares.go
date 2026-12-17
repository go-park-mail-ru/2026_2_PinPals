package social

import (
	"math"
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
)

func (h *Handler) createShare(w http.ResponseWriter, r *http.Request) {
	var input dto.CreateShareRequest
	if httpx.DecodeJSON(w, r, &input) != nil {
		return
	}
	if input.ResourceID < 1 || input.ResourceID > math.MaxInt32 {
		httpx.WriteError(w, http.StatusBadRequest, "share must reference an existing pin or desk")
		return
	}
	result, ok := call(h, w, r, &pb.CreateShareRequest{
		ResourceType:   input.ResourceType,
		ResourceId:     int32(input.ResourceID),
		ExpiresInHours: int64(input.ExpiresInHours),
	}, h.client.CreateShare)
	if !ok {
		return
	}
	response := dto.ShareToHTTP(result.Share)
	response.URL = h.baseURL + "/share/" + result.Token
	httpx.WriteJSON(w, http.StatusCreated, response)
}

func (h *Handler) getShare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	v, ok := call(h, w, r, &pb.GetShareRequest{Token: r.PathValue("token")}, h.client.GetShare)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ShareViewToHTTP(v))
}

func (h *Handler) listShares(w http.ResponseWriter, r *http.Request) {
	limit, before, ok := paginationParams(w, r)
	if !ok {
		return
	}
	v, ok := call(h, w, r, &pb.ListSharesRequest{Limit: int32(limit),
		BeforeId: before}, h.client.ListShares)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ShareListToHTTP(v))
}

func (h *Handler) revokeShare(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "shareID")
	if !ok {
		return
	}
	if _, ok := call(h, w, r, &pb.RevokeShareRequest{ShareId: id}, h.client.RevokeShare); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}
