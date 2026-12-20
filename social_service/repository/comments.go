package repository

import (
	"context"
	"errors"

	"2026_2_PinPals/social_service/domain"
	"github.com/jackc/pgx/v5"
)

// A single statement distinguishes a visible pin with no comments from a
// deleted or hidden pin, including during concurrent publication changes.
func (p *Postgres) ListComments(ctx context.Context, pinID int64, limit int, beforeID int64) ([]domain.Comment, *int64, error) {
	rows, err := p.pool.Query(ctx, `
SELECT coalesce(c.comment_id,0),p.pin_id,coalesce(c.author_id,0),coalesce(c.name,''),
       coalesce(c.user_tag,''),coalesce(c.body,''),coalesce(c.created_at,p.created_at),coalesce(c.updated_at,p.updated_at)
FROM pin p
JOIN "user" owner ON owner.user_id=p.creator_id AND owner.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT c.comment_id,c.author_id,u.name,u.user_tag,c.body,c.created_at,c.updated_at
    FROM pin_comment c JOIN "user" u ON u.user_id=c.author_id AND u.deleted_at IS NULL
    WHERE c.pin_id=p.pin_id AND c.deleted_at IS NULL AND ($2::bigint=0 OR c.comment_id<$2)
    ORDER BY c.comment_id DESC LIMIT $3
) c ON true
WHERE p.pin_id=$1 AND p.deleted_at IS NULL
ORDER BY c.comment_id DESC`, pinID, beforeID, limit+1)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]domain.Comment, 0, limit+1)
	var found bool
	for rows.Next() {
		var c domain.Comment
		if err := rows.Scan(&c.ID, &c.PinID, &c.AuthorID, &c.AuthorName, &c.AuthorTag, &c.Body, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, nil, err
		}
		found = true
		if c.ID != 0 {
			items = append(items, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if !found {
		return nil, nil, domain.ErrNotFound
	}
	if len(items) > limit {
		return items[:limit], &items[limit-1].ID, nil
	}
	return items, nil, nil
}

func (p *Postgres) CreateComment(ctx context.Context, authorID int, pinID int64, body string) (*domain.Comment, error) {
	var c domain.Comment
	err := p.pool.QueryRow(ctx, `
WITH visible_pin AS (
    SELECT p.pin_id FROM pin p
    JOIN "user" owner ON owner.user_id=p.creator_id AND owner.deleted_at IS NULL
    WHERE p.pin_id=$1 AND p.deleted_at IS NULL
    FOR SHARE OF p
), author AS (
    SELECT user_id,name,user_tag FROM "user" WHERE user_id=$2 AND deleted_at IS NULL FOR SHARE
), inserted AS (
    INSERT INTO pin_comment(pin_id,author_id,body)
    SELECT visible_pin.pin_id,author.user_id,$3 FROM visible_pin CROSS JOIN author
    RETURNING comment_id,pin_id,author_id,body,created_at,updated_at
)
SELECT c.comment_id,c.pin_id,c.author_id,a.name,a.user_tag,c.body,c.created_at,c.updated_at
FROM inserted c JOIN author a ON a.user_id=c.author_id`, pinID, authorID, body).
		Scan(&c.ID, &c.PinID, &c.AuthorID, &c.AuthorName, &c.AuthorTag, &c.Body, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &c, err
}

func (p *Postgres) UpdateComment(ctx context.Context, actorID int, commentID int64, body string) (*domain.Comment, error) {
	var c domain.Comment
	err := p.pool.QueryRow(ctx, `UPDATE pin_comment c SET body=$3,updated_at=now()
FROM pin p, "user" u
WHERE c.comment_id=$1 AND c.author_id=$2 AND c.deleted_at IS NULL
  AND p.pin_id=c.pin_id AND p.deleted_at IS NULL
  AND u.user_id=c.author_id AND u.deleted_at IS NULL
RETURNING c.comment_id,c.pin_id,c.author_id,u.name,u.user_tag,c.body,c.created_at,c.updated_at`, commentID, actorID, body).
		Scan(&c.ID, &c.PinID, &c.AuthorID, &c.AuthorName, &c.AuthorTag, &c.Body, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &c, err
}

func (p *Postgres) DeleteComment(ctx context.Context, actorID int, commentID int64) error {
	tag, err := p.pool.Exec(ctx, `UPDATE pin_comment c SET deleted_at=now(),updated_at=now()
FROM pin p WHERE c.comment_id=$1 AND c.deleted_at IS NULL
AND p.pin_id=c.pin_id AND p.deleted_at IS NULL
AND (c.author_id=$2 OR EXISTS(SELECT FROM "user" WHERE user_id=$2 AND is_admin AND deleted_at IS NULL))`, commentID, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
