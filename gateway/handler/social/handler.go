package social

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"2026_2_PinPals/gateway/handler"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	client  pb.SocialServiceClient
	rpc     handler.RPC
	baseURL string
}

func NewHandler(client pb.SocialServiceClient, rpc handler.RPC, baseURL string) *Handler {
	return &Handler{client: client, rpc: rpc, baseURL: strings.TrimRight(baseURL, "/")}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/social/shares/{token}", h.getShare)
	mux.HandleFunc("GET /api/v1/social/shares", h.listShares)
	mux.HandleFunc("POST /api/v1/social/shares", h.createShare)
	mux.HandleFunc("DELETE /api/v1/social/shares/{shareID}", h.revokeShare)
	mux.HandleFunc("GET /api/v1/social/pins/{pinID}/comments", h.listComments)
	mux.HandleFunc("POST /api/v1/social/pins/{pinID}/comments", h.createComment)
	mux.HandleFunc("PATCH /api/v1/social/comments/{commentID}", h.updateComment)
	mux.HandleFunc("DELETE /api/v1/social/comments/{commentID}", h.deleteComment)
	mux.HandleFunc("GET /api/v1/notifications", h.listNotifications)
	mux.HandleFunc("GET /api/v1/notifications/unread-count", h.unreadCount)
	mux.HandleFunc("PATCH /api/v1/notifications/read-all", h.markAllRead)
	mux.HandleFunc("PATCH /api/v1/notifications/{notificationID}/read", h.markRead)
}

func call[Req, Resp any](
	h *Handler,
	w http.ResponseWriter,
	r *http.Request,
	request *Req,
	invoke func(context.Context, *Req, ...grpc.CallOption) (*Resp, error),
) (*Resp, bool) {
	return handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, q *Req) (*Resp, error) { return invoke(ctx, q) })
}

func optionalTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func paginationParams(w http.ResponseWriter, r *http.Request) (int, int64, bool) {
	limit := 0
	before := int64(0)
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit")
			return 0, 0, false
		}
	}
	if raw := r.URL.Query().Get("before_id"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid before_id")
			return 0, 0, false
		}
	}
	return limit, before, true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	bits := 64
	if name == "pinID" {
		bits = 32
	}
	id, err := strconv.ParseInt(r.PathValue(name), 10, bits)
	if err != nil || id < 1 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid identifier")
		return 0, false
	}
	return id, true
}
