package social

import (
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
)

func (h *Handler) unreadCount(w http.ResponseWriter, r *http.Request) {
	v, ok := call(h, w, r, &pb.UnreadCountRequest{}, h.client.UnreadCount)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.UnreadCountResponse{Count: v.Count})
}

func (h *Handler) listNotifications(w http.ResponseWriter, r *http.Request) {
	limit, before, ok := paginationParams(w, r)
	if !ok {
		return
	}
	v, ok := call(h, w, r, &pb.ListNotificationsRequest{Limit: int32(limit),
		BeforeId: before}, h.client.ListNotifications)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.NotificationListToHTTP(v))
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "notificationID")
	if !ok {
		return
	}
	if _, ok := call(h, w, r, &pb.MarkNotificationReadRequest{NotificationId: id}, h.client.MarkNotificationRead); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) markAllRead(w http.ResponseWriter, r *http.Request) {
	if _, ok := call(h, w, r, &pb.MarkAllNotificationsReadRequest{}, h.client.MarkAllNotificationsRead); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}
