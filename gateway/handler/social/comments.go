package social

import (
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
)

func commentDTO(v *pb.Comment) dto.CommentResponse {
	return dto.CommentResponse{
		ID:         v.Id,
		PinID:      int64(v.PinId),
		AuthorID:   int(v.AuthorId),
		AuthorName: v.AuthorName,
		AuthorTag:  v.AuthorTag,
		Body:       v.Body,
		CreatedAt:  v.CreatedAt.AsTime(),
		UpdatedAt:  v.UpdatedAt.AsTime(),
	}
}

func (h *Handler) createComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "pinID")
	if !ok {
		return
	}
	var input dto.CommentRequest
	if httpx.DecodeJSON(w, r, &input) != nil {
		return
	}
	v, ok := call(h, w, r, &pb.CreateCommentRequest{PinId: int32(id),
		Body: input.Body}, h.client.CreateComment)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, commentDTO(v.Comment))
}

func (h *Handler) updateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "commentID")
	if !ok {
		return
	}
	var input dto.CommentRequest
	if httpx.DecodeJSON(w, r, &input) != nil {
		return
	}
	v, ok := call(h, w, r, &pb.UpdateCommentRequest{CommentId: id,
		Body: input.Body}, h.client.UpdateComment)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, commentDTO(v.Comment))
}

func (h *Handler) listComments(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "pinID")
	if !ok {
		return
	}

	limit, before, ok := paginationParams(w, r)
	if !ok {
		return
	}
	v, ok := call(h, w, r, &pb.ListCommentsRequest{PinId: int32(id),
		Limit:    int32(limit),
		BeforeId: before}, h.client.ListComments)
	if !ok {
		return
	}
	out := dto.CommentListResponse{Items: make([]dto.CommentResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId}
	for _, item := range v.Items {
		out.Items = append(out.Items, commentDTO(item))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "commentID")
	if !ok {
		return
	}
	if _, ok := call(h, w, r, &pb.DeleteCommentRequest{CommentId: id}, h.client.DeleteComment); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}
