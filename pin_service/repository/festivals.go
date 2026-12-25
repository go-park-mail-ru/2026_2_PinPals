package repository

import (
	"context"
	"errors"
	"time"

	d "2026_2_PinPals/pin_service/domain"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) IsAdmin(ctx context.Context, id int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM "user" WHERE user_id=$1 AND is_admin AND deleted_at IS NULL)`, id).Scan(&ok)
	return ok, err
}

func (r *Repository) Profile(ctx context.Context, id int) (v d.FestivalProfile, err error) {
	err = r.pool.QueryRow(ctx, `SELECT is_admin,coalesce(sum(reward),0)::bigint,count(*) FILTER(WHERE place=1)
FROM "user" LEFT JOIN festival_result ON user_id=author_id WHERE user_id=$1 AND deleted_at IS NULL GROUP BY user_id`, id).Scan(&v.Admin, &v.Coins, &v.Wins)
	return
}

func scanFestival(row pgx.Row) (v d.Festival, err error) {
	err = row.Scan(&v.ID, &v.Name, &v.Description, &v.CreatedAt, &v.EndsAt, &v.ClosedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = d.ErrFestivalMissing
	}
	return
}

func (r *Repository) CreateFestival(ctx context.Context, uid int, v d.Festival) (d.Festival, error) {
	return scanFestival(r.pool.QueryRow(ctx, `INSERT INTO festival(admin_id,name,description,ends_at) VALUES($1,$2,$3,$4) RETURNING id,name,description,created_at,ends_at,closed_at`, uid, v.Name, v.Description, v.EndsAt))
}

func (r *Repository) SettleDue(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `SELECT settle_festival(id,false) FROM (SELECT id FROM festival WHERE closed_at IS NULL AND ends_at<=now() ORDER BY id) due`)
	return err
}

func (r *Repository) Festival(ctx context.Context, id int32, force bool) (d.Festival, error) {
	if _, err := r.pool.Exec(ctx, `SELECT settle_festival($1,$2)`, id, force); err != nil {
		return d.Festival{}, err
	}
	return scanFestival(r.pool.QueryRow(ctx, "SELECT id,name,description,created_at,ends_at,closed_at FROM festival WHERE id=$1", id))
}

func (r *Repository) Festivals(ctx context.Context, q d.FestivalPage) ([]d.Festival, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name,description,created_at,ends_at,closed_at FROM festival WHERE $1='' OR ($1='closed')=(closed_at IS NOT NULL) ORDER BY id DESC LIMIT $2 OFFSET $3`, q.Sort, q.Limit, q.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[d.Festival])
}

type queryOne interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func quota(ctx context.Context, db queryOne, id int32, uid int) (v d.Quota, err error) {
	var used int32
	var open, eligible bool
	err = db.QueryRow(ctx, `SELECT u.created_at+interval '24 hours',u.created_at+interval '24 hours'<=clock_timestamp(),
 f.closed_at IS NULL AND f.ends_at>clock_timestamp(),
 (SELECT count(*) FROM festival_entry WHERE festival_id=f.id AND author_id=u.user_id),
 coalesce(r.place,0),coalesce(r.reward,0)
 FROM festival f CROSS JOIN "user" u LEFT JOIN festival_result r ON r.author_id=u.user_id AND r.festival_id=$1
 WHERE f.id=$1 AND u.user_id=$2 AND u.deleted_at IS NULL`, id, uid).Scan(&v.EligibleAt, &eligible, &open, &used, &v.Place, &v.Reward)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, d.ErrFestivalMissing
	}
	v.ApplyParticipation(used, open, eligible)
	return
}

func (r *Repository) Quota(ctx context.Context, id int32, uid int) (d.Quota, error) {
	return quota(ctx, r.pool, id, uid)
}

// Submissions and settlement take an exclusive row lock. Votes share the lock.
func lockFestival(ctx context.Context, tx pgx.Tx, id int32, exclusive bool) error {
	lock := " FOR SHARE"
	if exclusive {
		lock = " FOR UPDATE"
	}
	var end time.Time
	var closed bool
	err := tx.QueryRow(ctx, "SELECT ends_at,closed_at IS NOT NULL FROM festival WHERE id=$1"+lock, id).Scan(&end, &closed)
	if errors.Is(err, pgx.ErrNoRows) {
		return d.ErrFestivalMissing
	}
	if err != nil {
		return err
	}
	var expired bool
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()>=$1::timestamptz", end).Scan(&expired); err != nil {
		return err
	}
	if closed || expired {
		return d.ErrFestivalClosed
	}
	return nil
}

func (r *Repository) Submit(ctx context.Context, id, pin int32, uid int) (v d.Quota, err error) {
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockFestival(ctx, tx, id, true); e != nil {
			return e
		}
		q, e := quota(ctx, tx, id, uid)
		if e != nil {
			return e
		}
		if q.Remaining == 0 {
			return d.ErrEntryLimit
		}
		if !q.CanSubmit {
			return d.ErrTooNew
		}
		tag, e := tx.Exec(ctx, `INSERT INTO festival_entry(festival_id,pin_id,author_id)
SELECT $1,pin_id,creator_id FROM pin WHERE pin_id=$2 AND creator_id=$3 AND deleted_at IS NULL
ON CONFLICT DO NOTHING`, id, pin, uid)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			var duplicate bool
			if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM festival_entry WHERE festival_id=$1 AND pin_id=$2 AND author_id=$3)", id, pin, uid).Scan(&duplicate); e != nil {
				return e
			}
			if duplicate {
				return d.ErrDuplicateEntry
			}
			return d.ErrFestivalMissing
		}
		v, e = quota(ctx, tx, id, uid)
		return e
	})
	return
}

func (r *Repository) Vote(ctx context.Context, id, pin int32, uid int, active bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockFestival(ctx, tx, id, false); e != nil {
			return e
		}
		var author int
		e := tx.QueryRow(ctx, `SELECT author_id FROM festival_entry JOIN pin USING(pin_id) JOIN "user" u ON u.user_id=$3
WHERE festival_id=$1 AND pin_id=$2 AND pin.deleted_at IS NULL AND u.deleted_at IS NULL`, id, pin, uid).Scan(&author)
		if errors.Is(e, pgx.ErrNoRows) {
			return d.ErrFestivalMissing
		}
		if e != nil {
			return e
		}
		if author == uid {
			return d.ErrSelfVote
		}
		sql := "DELETE FROM festival_vote WHERE festival_id=$1 AND pin_id=$2 AND voter_id=$3"
		if active {
			sql = "INSERT INTO festival_vote VALUES($1,$2,$3) ON CONFLICT DO NOTHING"
		}
		_, e = tx.Exec(ctx, sql, id, pin, uid)
		return e
	})
}

// Withdraw deletes the submission together with its festival votes.
// The exclusive lock keeps new votes out until the transaction ends.
func (r *Repository) Withdraw(ctx context.Context, id, pin int32, uid int, moderator bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockFestival(ctx, tx, id, true); e != nil {
			return e
		}
		var author int
		e := tx.QueryRow(ctx, "SELECT author_id FROM festival_entry WHERE festival_id=$1 AND pin_id=$2", id, pin).Scan(&author)
		if errors.Is(e, pgx.ErrNoRows) {
			return d.ErrFestivalMissing
		}
		if e != nil {
			return e
		}
		if author != uid && !moderator {
			return d.ErrFestivalForbidden
		}
		// festival_vote references festival_entry, so votes are deleted first.
		if _, e = tx.Exec(ctx, "DELETE FROM festival_vote WHERE festival_id=$1 AND pin_id=$2", id, pin); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "DELETE FROM festival_entry WHERE festival_id=$1 AND pin_id=$2", id, pin)
		return e
	})
}

// A missing pin is distinct from an existing pin with no submissions.
// The deadline applies even before the background settlement commits.
func (r *Repository) PinFestivals(ctx context.Context, pinID int32, festivalID *int32, uid int, moderator bool) (d.PinFestivals, error) {
	const query = `
 SELECT coalesce(array_agg(f.id ORDER BY f.id DESC)
   FILTER (WHERE f.closed_at IS NULL AND f.ends_at>now()),'{}'),
   coalesce(array_agg(f.id ORDER BY f.id DESC)
   FILTER (WHERE f.closed_at IS NOT NULL OR f.ends_at<=now()),'{}'),
 coalesce(array_agg(f.id ORDER BY f.id DESC)
   FILTER (WHERE f.closed_at IS NULL AND f.ends_at>now()
     AND (e.author_id=$3 OR $4::boolean)),'{}')
 FROM pin p
 LEFT JOIN festival_entry e ON e.pin_id=p.pin_id AND ($2::integer IS NULL OR e.festival_id=$2)
 LEFT JOIN festival f ON f.id=e.festival_id
 WHERE p.pin_id=$1 AND p.deleted_at IS NULL
 GROUP BY p.pin_id`
	var v d.PinFestivals
	err := r.pool.QueryRow(ctx, query, pinID, festivalID, uid, moderator).
		Scan(&v.ActiveIDs, &v.ClosedIDs, &v.WithdrawableIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, d.ErrFestivalMissing
	}
	return v, err
}

func (r *Repository) FestivalExists(ctx context.Context, id int32) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM festival WHERE id=$1)", id).Scan(&exists)
	return exists, err
}
