package dto

import (
	"testing"
	"time"

	pb "2026_2_PinPals/gen/social/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestCommentListToHTTP(t *testing.T) {
	created := time.Unix(100, 0).UTC()
	updated := created.Add(time.Minute)
	cursor := int64(42)
	got := CommentListToHTTP(&pb.ListCommentsResponse{
		Items:        []*pb.Comment{{Id: 42, PinId: 5, AuthorId: 7, AuthorName: "Ann", AuthorTag: "ann", Body: "Hello", CreatedAt: timestamppb.New(created), UpdatedAt: timestamppb.New(updated)}},
		NextBeforeId: &cursor,
	})
	want := CommentResponse{ID: 42, PinID: 5, AuthorID: 7, AuthorName: "Ann", AuthorTag: "ann", Body: "Hello", CreatedAt: created, UpdatedAt: updated}
	if len(got.Items) != 1 || got.Items[0] != want || got.NextBeforeID == nil || *got.NextBeforeID != 42 {
		t.Fatalf("unexpected page: %+v", got)
	}
}

func TestEmptyListsToHTTP(t *testing.T) {
	if CommentListToHTTP(&pb.ListCommentsResponse{}).Items == nil ||
		ShareListToHTTP(&pb.ListSharesResponse{}).Items == nil ||
		NotificationListToHTTP(&pb.ListNotificationsResponse{}).Items == nil {
		t.Fatal("empty lists must serialize as arrays")
	}
}

func TestShareToHTTP(t *testing.T) {
	expires := time.Unix(100, 0).UTC()
	got := ShareToHTTP(&pb.Share{ExpiresAt: timestamppb.New(expires)})
	if got.RevokedAt != nil || got.ExpiresAt == nil || !got.ExpiresAt.Equal(expires) {
		t.Fatalf("unexpected timestamps: %+v", got)
	}
	image := "pin one.jpg"
	view := ShareViewToHTTP(&pb.GetShareResponse{ImageUrl: &image})
	if view.ImageURL == nil || *view.ImageURL != "/images/pin%20one.jpg" {
		t.Fatalf("unexpected view: %+v", view)
	}
}

func TestNotificationToHTTP(t *testing.T) {
	actor := int32(12)
	got := NotificationToHTTP(&pb.Notification{ActorId: &actor})
	if got.ActorID == nil || *got.ActorID != 12 || got.ReadAt != nil {
		t.Fatalf("unexpected notification: %+v", got)
	}
	if NotificationToHTTP(&pb.Notification{}).ActorID != nil {
		t.Fatal("missing actor must remain nil")
	}
}
