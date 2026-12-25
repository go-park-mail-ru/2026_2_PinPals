package dto

import (
	"time"

	pb "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/images"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func optionalTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func CommentToHTTP(v *pb.Comment) CommentResponse {
	return CommentResponse{ParentID: v.ParentId, AuthorAvatarURL: avatar(v.AuthorAvatarUrl),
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

func CommentListToHTTP(v *pb.ListCommentsResponse) CommentListResponse {
	out := CommentListResponse{TotalCount: v.TotalCount,
		Items:        make([]CommentResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId,
	}
	for _, item := range v.Items {
		out.Items = append(out.Items, CommentToHTTP(item))
	}
	return out
}

func ShareToHTTP(v *pb.Share) ShareResponse {
	return ShareResponse{
		ID:           v.Id,
		ResourceType: v.ResourceType,
		ResourceID:   int64(v.ResourceId),
		CreatedAt:    v.CreatedAt.AsTime(),
		ExpiresAt:    optionalTime(v.ExpiresAt),
		RevokedAt:    optionalTime(v.RevokedAt),
	}
}

func ShareViewToHTTP(v *pb.GetShareResponse) ShareViewResponse {
	out := ShareViewResponse{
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
	return out
}

func ShareListToHTTP(v *pb.ListSharesResponse) ShareListResponse {
	out := ShareListResponse{
		Items:        make([]ShareResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId,
	}
	for _, item := range v.Items {
		out.Items = append(out.Items, ShareToHTTP(item))
	}
	return out
}

func NotificationToHTTP(v *pb.Notification) NotificationResponse {
	out := NotificationResponse{ActorAvatarURL: avatar(v.ActorAvatarUrl),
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

func NotificationListToHTTP(v *pb.ListNotificationsResponse) NotificationListResponse {
	out := NotificationListResponse{
		Items:        make([]NotificationResponse, 0, len(v.Items)),
		NextBeforeID: v.NextBeforeId,
	}
	for _, item := range v.Items {
		out.Items = append(out.Items, NotificationToHTTP(item))
	}
	return out
}

func avatar(v *string) *string {
	if v == nil || *v == "" {
		return nil
	}
	u := images.PublicURL("", *v)
	return &u
}
