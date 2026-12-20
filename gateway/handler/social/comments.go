package social

import (
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
)

func (h *Handler) createComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "pinID")
	if !ok {
		return
	}
	var input dto.CommentRequest
	if httpx.DecodeJSON(w, r, &input) != nil {
		return
	}
	v, ok := call(h, w, r, &pb.CreateCommentRequest{ParentId: input.ParentID, PinId: int32(id),
		Body: input.Body}, h.client.CreateComment)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.CommentToHTTP(v.Comment))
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
	if input.ParentID != nil {
		httpx.WriteError(w, 400, "нельзя менять родительский комментарий")
		return
	}
	v, ok := call(h, w, r, &pb.UpdateCommentRequest{CommentId: id,
		Body: input.Body}, h.client.UpdateComment)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.CommentToHTTP(v.Comment))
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
	httpx.WriteJSON(w, http.StatusOK, dto.CommentListToHTTP(v))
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
