package repository

import (
	"context"
	"errors"

	"2026_2_PinPals/social_service/domain"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) ListNotifications(ctx context.Context, userID, limit int, beforeID int64) ([]domain.Notification, *int64, error) {
	rows, err := p.pool.Query(ctx, `SELECT n.notification_id,n.notification_type,n.resource_type,n.resource_id,n.comment_id,u.user_id,u.name,u.user_tag,u.avatar_url,n.created_at,n.read_at
FROM notification n LEFT JOIN "user" u ON u.user_id=n.actor_id AND u.deleted_at IS NULL
WHERE n.recipient_id=$1 AND NOT hidden AND ($2::bigint=0 OR n.notification_id<$2)
ORDER BY n.notification_id DESC LIMIT $3`, userID, beforeID, limit+1)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]domain.Notification, 0, limit+1)
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.ResourceType, &n.ResourceID, &n.CommentID, &n.ActorID, &n.ActorName, &n.ActorTag, &n.ActorAvatarURL, &n.CreatedAt, &n.ReadAt); err != nil {
			return nil, nil, err
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var next *int64
	if len(items) > limit {
		id := items[limit-1].ID
		next = &id
		items = items[:limit]
	}
	return items, next, nil
}

func (p *Postgres) UnreadCount(ctx context.Context, userID int) (int64, error) {
	var count int64
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM notification WHERE recipient_id=$1 AND NOT hidden AND read_at IS NULL`, userID).Scan(&count)
	return count, err
}

func (p *Postgres) MarkNotificationRead(ctx context.Context, userID int, id int64) error {
	tag, err := p.pool.Exec(ctx, `UPDATE notification SET read_at=coalesce(read_at,now()) WHERE notification_id=$1 AND recipient_id=$2 AND NOT hidden`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (p *Postgres) MarkAllNotificationsRead(ctx context.Context, userID int) error {
	_, err := p.pool.Exec(ctx, `UPDATE notification SET read_at=now() WHERE recipient_id=$1 AND NOT hidden AND read_at IS NULL`, userID)
	return err
}

func (p *Postgres) Event(ctx context.Context, uid int, id int64) (*domain.Notification, error) {
	var n domain.Notification
	err := p.pool.QueryRow(ctx, `SELECT n.notification_id,n.notification_type,n.resource_type,n.resource_id,n.comment_id,
 u.user_id,u.name,u.user_tag,u.avatar_url,n.created_at,n.read_at
 FROM notification n LEFT JOIN "user" u ON u.user_id=n.actor_id AND u.deleted_at IS NULL
 WHERE n.notification_id=$1 AND n.recipient_id=$2 AND NOT hidden`, id, uid).Scan(
		&n.ID, &n.Type, &n.ResourceType, &n.ResourceID, &n.CommentID, &n.ActorID, &n.ActorName, &n.ActorTag, &n.ActorAvatarURL, &n.CreatedAt, &n.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &n, err
}
