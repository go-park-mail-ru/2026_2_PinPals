package social

import (
	"math"
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
	"2026_2_PinPals/pkg/images"
)

func shareDTO(v *pb.Share) dto.ShareResponse {
	return dto.ShareResponse{
		ID:           v.Id,
		ResourceType: v.ResourceType,
		ResourceID:   int64(v.ResourceId),
		CreatedAt:    v.CreatedAt.AsTime(),
		ExpiresAt:    optionalTime(v.ExpiresAt),
		RevokedAt:    optionalTime(v.RevokedAt),
	}
}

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
	response := shareDTO(result.Share)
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
	out := dto.ShareViewResponse{
		ShareID:      v.ShareId,
		ResourceType: v.ResourceType,
		ResourceID:   int64(v.ResourceId),
		Title:        v.Title,
		Description:  v.Description,
		OwnerID:      int(v.OwnerId),
		OwnerName:    v.OwnerName,
		OwnerTag:     v.OwnerTag,
		CreatedAt:    v.CreatedAt.AsTime(),
	}
	if v.ImageUrl != nil {
		url := images.PublicURL("", *v.ImageUrl)
		out.ImageURL = &url
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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
	out := dto.ShareListResponse{Items: make([]dto.ShareResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId}
	for _, item := range v.Items {
		out.Items = append(out.Items, shareDTO(item))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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
