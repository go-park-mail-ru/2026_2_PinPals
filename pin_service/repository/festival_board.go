package repository

import (
	"context"
	"time"

	d "2026_2_PinPals/pin_service/domain"

	"github.com/jackc/pgx/v5"
)

const entryColumns = `p.pin_id,p.author_id,p.name,p.image_url,p.submitted_at,p.likes,p.votes,
 EXISTS(SELECT FROM festival_vote v WHERE v.festival_id=$1 AND v.pin_id=p.pin_id AND v.voter_id=$2),
 p.author,p.avatar_url`

func (r *Repository) FestivalPins(ctx context.Context, q d.FestivalPage, uid int) ([]d.FestivalPin, error) {
	order := "p.submitted_at DESC,p.pin_id DESC"
	switch q.Sort {
	case "likes":
		order = "p.likes DESC," + order
	case "votes":
		order = "p.votes DESC," + order
	case "oldest":
		order = "p.submitted_at,p.pin_id"
	}
	// Compute only the sort keys before pagination. Repeat the order after
	// fetching the full rows because a join need not preserve the page order.
	rows, err := r.pool.Query(ctx, `WITH page AS MATERIALIZED (
    SELECT p.pin_id
    FROM festival_pins p
    WHERE p.festival_id = $1
    ORDER BY `+order+`
    LIMIT $3 OFFSET $4
)
SELECT `+entryColumns+`
FROM page s
CROSS JOIN LATERAL (
    SELECT * FROM festival_pins
    WHERE festival_id = $1 AND pin_id = s.pin_id
    LIMIT 1
) p
ORDER BY `+order, q.ID, uid, q.Limit, q.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[d.FestivalPin])
}

func (r *Repository) Board(ctx context.Context, q d.FestivalPage, uid int) ([]d.Rank, error) {
	// Rank all authors before pagination. A missing best pin must not hide
	// an archived result, so the per-page lookup uses a left join.
	rows, err := r.pool.Query(ctx, `WITH board AS (
 SELECT r.*,0::bigint AS reward FROM festival_ranking r JOIN festival f ON f.id=r.festival_id
 WHERE festival_id=$1 AND f.closed_at IS NULL
 UNION ALL SELECT * FROM festival_result WHERE festival_id=$1
), page AS MATERIALIZED (
    SELECT * FROM board
    ORDER BY place
    LIMIT $3 OFFSET $4
)
SELECT b.place,b.author_id,b.author,b.avatar_url,b.votes,
 (SELECT count(*) FROM festival_result w JOIN festival past ON past.id=w.festival_id
 WHERE w.author_id=b.author_id AND w.place=1 AND (f.closed_at IS NULL OR past.closed_at<=f.closed_at)),
 b.reward,p.pin_id,p.name,p.image_url,p.submitted_at,p.likes,p.votes,
 EXISTS(SELECT FROM festival_vote v WHERE v.festival_id=$1 AND v.pin_id=b.best_id AND v.voter_id=$2)
FROM page b JOIN festival f ON f.id=b.festival_id
LEFT JOIN LATERAL (
    SELECT * FROM festival_pins
    WHERE festival_id = $1 AND pin_id = b.best_id
    LIMIT 1
) p ON true
ORDER BY b.place`, q.ID, uid, q.Limit, q.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v d.Rank, err error) {
		var pin d.FestivalPin
		var id *int32
		var name, image *string
		var likes, votes *int64
		var published *time.Time
		err = row.Scan(&v.Place, &v.AuthorID, &v.Author, &v.AvatarURL, &v.Votes, &v.Wins, &v.Reward, &id, &name, &image, &published, &likes, &votes, &pin.Voted)
		if err == nil && id != nil {
			pin.ID, pin.Name, pin.ImageURL, pin.PublishedAt, pin.Likes, pin.Votes = *id, *name, *image, *published, *likes, *votes
			pin.AuthorID, pin.Author, pin.AvatarURL = v.AuthorID, v.Author, v.AvatarURL
			v.Best = &pin
		}
		return
	})
}
