package usecase

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	d "2026_2_PinPals/pin_service/domain"
)

type FestivalRepository interface {
	PinFestivals(context.Context, int32, *int32, int, bool) (d.PinFestivals, error)
	IsAdmin(context.Context, int) (bool, error)
	CreateFestival(context.Context, int, d.Festival) (d.Festival, error)
	Festival(context.Context, int32, bool) (d.Festival, error)
	Festivals(context.Context, d.FestivalPage) ([]d.Festival, error)
	SettleDue(context.Context) error
	FestivalExists(context.Context, int32) (bool, error)
	Profile(context.Context, int) (d.FestivalProfile, error)
	Quota(context.Context, int32, int) (d.Quota, error)
	FestivalPins(context.Context, d.FestivalPage, int) ([]d.FestivalPin, error)
	Board(context.Context, d.FestivalPage, int) ([]d.Rank, error)
	Submit(context.Context, int32, int32, int) (d.Quota, error)
	Vote(context.Context, int32, int32, int, bool) error
	Withdraw(context.Context, int32, int32, int, bool) error
}

type Festivals struct{ repo FestivalRepository }

func NewFestivals(r FestivalRepository) *Festivals { return &Festivals{r} }
func (s *Festivals) admin(ctx context.Context, uid int) error {
	ok, e := s.repo.IsAdmin(ctx, uid)
	if e != nil {
		return e
	}
	if !ok {
		return d.ErrFestivalForbidden
	}
	return nil
}

func (s *Festivals) Create(ctx context.Context, uid int, v d.Festival) (d.Festival, error) {
	if e := s.admin(ctx, uid); e != nil {
		return d.Festival{}, e
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || utf8.RuneCountInString(v.Name) > 120 || utf8.RuneCountInString(v.Description) > 2000 || !v.EndsAt.After(time.Now()) {
		return d.Festival{}, d.ErrFestivalInput
	}
	return s.repo.CreateFestival(ctx, uid, v)
}

func (s *Festivals) Close(ctx context.Context, id int32, uid int) (d.Festival, error) {
	if e := s.admin(ctx, uid); e != nil {
		return d.Festival{}, e
	}
	return s.repo.Festival(ctx, id, true)
}

func (s *Festivals) Get(ctx context.Context, id int32) (d.Festival, error) {
	if id < 1 {
		return d.Festival{}, d.ErrFestivalInput
	}
	return s.repo.Festival(ctx, id, false)
}

const defaultFestivalPageSize = 25

func page(q *d.FestivalPage) bool {
	if q.Limit == 0 {
		q.Limit = defaultFestivalPageSize
	}
	return q.Limit > 0 && q.Limit <= 100 && q.Offset >= 0
}

func (s *Festivals) List(ctx context.Context, q d.FestivalPage) ([]d.Festival, error) {
	if !page(&q) || (q.Sort != "" && q.Sort != "open" && q.Sort != "closed") {
		return nil, d.ErrFestivalInput
	}
	return s.repo.Festivals(ctx, q)
}

func (s *Festivals) Profile(ctx context.Context, uid int) (d.FestivalProfile, error) {
	return s.repo.Profile(ctx, uid)
}

func (s *Festivals) Quota(ctx context.Context, id int32, uid int) (d.Quota, error) {
	if _, e := s.Get(ctx, id); e != nil {
		return d.Quota{}, e
	}
	return s.repo.Quota(ctx, id, uid)
}

func (s *Festivals) Pins(ctx context.Context, q d.FestivalPage, uid int) ([]d.FestivalPin, error) {
	if !page(&q) {
		return nil, d.ErrFestivalInput
	}
	switch q.Sort {
	case "", "date", "oldest", "votes", "likes":
	default:
		return nil, d.ErrFestivalInput
	}
	if q.ID < 1 {
		return nil, d.ErrFestivalInput
	}
	rows, err := s.repo.FestivalPins(ctx, q, uid)
	if err == nil && len(rows) == 0 {
		err = s.checkEmptyPage(ctx, q.ID)
	}
	return rows, err
}

func (s *Festivals) Board(ctx context.Context, q d.FestivalPage, uid int) ([]d.Rank, error) {
	if !page(&q) {
		return nil, d.ErrFestivalInput
	}
	if q.ID < 1 {
		return nil, d.ErrFestivalInput
	}
	rows, err := s.repo.Board(ctx, q, uid)
	if err == nil && len(rows) == 0 {
		err = s.checkEmptyPage(ctx, q.ID)
	}
	return rows, err
}

func (s *Festivals) Submit(ctx context.Context, id, pin int32, uid int) (d.Quota, error) {
	if id < 1 || pin < 1 {
		return d.Quota{}, d.ErrFestivalInput
	}
	return s.repo.Submit(ctx, id, pin, uid)
}

func (s *Festivals) Vote(ctx context.Context, id, pin int32, uid int, active bool) error {
	if id < 1 || pin < 1 {
		return d.ErrFestivalInput
	}
	return s.repo.Vote(ctx, id, pin, uid, active)
}

func (s *Festivals) Withdraw(ctx context.Context, id, pin int32, uid int) error {
	if id < 1 || pin < 1 {
		return d.ErrFestivalInput
	}
	admin, err := s.repo.IsAdmin(ctx, uid)
	if err != nil {
		return err
	}
	return s.repo.Withdraw(ctx, id, pin, uid, admin)
}

func (s *Festivals) PinFestivals(ctx context.Context, pinID int32, festivalID *int32, uid int) (d.PinFestivals, error) {
	if pinID < 1 || (festivalID != nil && *festivalID < 1) {
		return d.PinFestivals{}, d.ErrFestivalInput
	}
	moderator := false
	if uid > 0 {
		var err error
		if moderator, err = s.repo.IsAdmin(ctx, uid); err != nil {
			return d.PinFestivals{}, err
		}
	}
	return s.repo.PinFestivals(ctx, pinID, festivalID, uid, moderator)
}

func (s *Festivals) SettleDue(ctx context.Context) error { return s.repo.SettleDue(ctx) }

// Details checks the deadline once for the whole festival screen.
func (s *Festivals) Details(ctx context.Context, id int32, uid int) (d.FestivalDetails, error) {
	f, err := s.Get(ctx, id)
	if err != nil {
		return d.FestivalDetails{}, err
	}
	out := d.FestivalDetails{Festival: f}
	if f.ClosedAt != nil {
		out.Leaderboard, err = s.repo.Board(ctx, d.FestivalPage{ID: id, Limit: defaultFestivalPageSize}, uid)
		if err != nil {
			return d.FestivalDetails{}, err
		}
	}
	if uid > 0 {
		quota, err := s.repo.Quota(ctx, id, uid)
		if err != nil {
			return d.FestivalDetails{}, err
		}
		out.Participation = &quota
	}
	return out, nil
}

// Only empty pages need a lookup to distinguish an empty result from a missing festival.
func (s *Festivals) checkEmptyPage(ctx context.Context, id int32) error {
	exists, err := s.repo.FestivalExists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return d.ErrFestivalMissing
	}
	return nil
}
