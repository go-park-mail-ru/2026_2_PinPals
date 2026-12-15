package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"2026_2_PinPals/social_service/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) CreateShare(ctx context.Context, ownerID int, kind string, resourceID int64, token string, expiresAt *time.Time) (*domain.Share, error) {
	var resourceQuery string
	switch kind {
	case "pin":
		resourceQuery = `SELECT p.pin_id FROM pin p JOIN "user" u ON u.user_id=p.creator_id
WHERE p.pin_id=$2 AND p.deleted_at IS NULL AND u.deleted_at IS NULL`
	case "desk":
		resourceQuery = `SELECT d.desk_id FROM desk d JOIN "user" u ON u.user_id=d.creator_id
WHERE d.desk_id=$2 AND d.deleted_at IS NULL AND d.entry_status=0 AND u.deleted_at IS NULL`
	default:
		return nil, domain.ErrInvalidShare
	}
	hash := sha256.Sum256([]byte(token))
	share := &domain.Share{OwnerID: ownerID, ResourceType: kind, ResourceID: resourceID, Token: token, ExpiresAt: expiresAt}
	err := p.pool.QueryRow(ctx, `INSERT INTO social_share(owner_id,resource_type,resource_id,token_hash,expires_at)
SELECT $1,$3,resource.id,$4,$5 FROM (`+resourceQuery+`) AS resource(id)
WHERE EXISTS (SELECT 1 FROM "user" WHERE user_id=$1 AND deleted_at IS NULL)
RETURNING share_id,created_at`, ownerID, resourceID, kind, hash[:], expiresAt).Scan(&share.ID, &share.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return share, err
}

func (p *Postgres) ListShares(ctx context.Context, ownerID, limit int, beforeID int64) ([]domain.Share, *int64, error) {
	rows, err := p.pool.Query(ctx, `SELECT share_id,resource_type,resource_id,created_at,expires_at,revoked_at
FROM social_share WHERE owner_id=$1 AND ($2::bigint=0 OR share_id<$2)
ORDER BY share_id DESC LIMIT $3`, ownerID, beforeID, limit+1)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]domain.Share, 0, limit+1)
	for rows.Next() {
		var item domain.Share
		if err := rows.Scan(&item.ID, &item.ResourceType, &item.ResourceID, &item.CreatedAt, &item.ExpiresAt, &item.RevokedAt); err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(items) > limit {
		return items[:limit], &items[limit-1].ID, nil
	}
	return items, nil, nil
}

func (p *Postgres) GetShare(ctx context.Context, token string) (*domain.ShareView, error) {
	hash := sha256.Sum256([]byte(token))
	var result domain.ShareView
	var desc, image *string
	err := p.pool.QueryRow(ctx, `
SELECT s.share_id,s.resource_type,s.resource_id,
       CASE WHEN s.resource_type='pin' THEN p.name ELSE d.name END,
       CASE WHEN s.resource_type='pin' THEN p.description ELSE d.description END,
       CASE WHEN s.resource_type='pin' THEN p.image_url ELSE d.avatar_img_url END,
       u.user_id,u.name,u.user_tag,s.created_at
FROM social_share s
JOIN "user" sharer ON sharer.user_id=s.owner_id AND sharer.deleted_at IS NULL
LEFT JOIN pin p ON s.resource_type='pin' AND p.pin_id=s.resource_id AND p.deleted_at IS NULL
LEFT JOIN desk d ON s.resource_type='desk' AND d.desk_id=s.resource_id AND d.deleted_at IS NULL AND d.entry_status=0
JOIN "user" u ON u.user_id=coalesce(p.creator_id,d.creator_id) AND u.deleted_at IS NULL
WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at>now())
  AND ((s.resource_type='pin' AND p.pin_id IS NOT NULL) OR (s.resource_type='desk' AND d.desk_id IS NOT NULL))`, hash[:]).Scan(
		&result.ShareID, &result.ResourceType, &result.ResourceID, &result.Title, &desc, &image, &result.OwnerID, &result.OwnerName, &result.OwnerTag, &result.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	result.Description, result.ImageURL = desc, image
	return &result, err
}

func (p *Postgres) RevokeShare(ctx context.Context, ownerID int, shareID int64) error {
	tag, err := p.pool.Exec(ctx, `UPDATE social_share SET revoked_at=now() WHERE share_id=$1 AND owner_id=$2 AND revoked_at IS NULL`, shareID, ownerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
