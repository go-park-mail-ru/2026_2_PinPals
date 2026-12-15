package social

import (
	"net/http"

	dto "2026_2_PinPals/gateway/dto/social"
	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/httpx"
)

func notificationDTO(v *pb.Notification) dto.NotificationResponse {
	out := dto.NotificationResponse{
		ID:           v.Id,
		Type:         v.Type,
		ResourceType: v.ResourceType,
		ResourceID:   v.ResourceId,
		CommentID:    v.CommentId,
		ActorName:    v.ActorName,
		ActorTag:     v.ActorTag,
		CreatedAt:    v.CreatedAt.AsTime(),
		ReadAt:       optionalTime(v.ReadAt),
	}
	if v.ActorId != nil {
		id := int(*v.ActorId)
		out.ActorID = &id
	}
	return out
}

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
	out := dto.NotificationListResponse{Items: make([]dto.NotificationResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId}
	for _, item := range v.Items {
		out.Items = append(out.Items, notificationDTO(item))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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
