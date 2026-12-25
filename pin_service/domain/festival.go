package domain

import (
	"errors"
	"time"
)

var (
	ErrFestivalForbidden = errors.New("недостаточно прав")
	ErrFestivalMissing   = errors.New("фестиваль или пин не найден")
	ErrFestivalClosed    = errors.New("фестиваль завершён")
	ErrTooNew            = errors.New("с регистрации должно пройти 24 часа")
	ErrEntryLimit        = errors.New("можно отправить не больше пяти пинов")
	ErrDuplicateEntry    = errors.New("пин уже участвует")
	ErrSelfVote          = errors.New("нельзя голосовать за свой пин")
	ErrFestivalInput     = errors.New("некорректные параметры фестиваля")
)

const MaxEntries = 5

type Festival struct {
	ID                int32
	Name, Description string
	CreatedAt, EndsAt time.Time
	ClosedAt          *time.Time
}

type FestivalProfile struct {
	Admin       bool
	Coins, Wins int64
}

type Quota struct {
	Remaining     int32
	EligibleAt    time.Time
	CanSubmit     bool
	Status        string
	Place, Reward int64
}

type FestivalPin struct {
	ID, AuthorID      int32
	Name, ImageURL    string
	PublishedAt       time.Time
	Likes, Votes      int64
	Voted             bool
	Author, AvatarURL string
}

type Rank struct {
	Place               int64
	AuthorID            int32
	Author, AvatarURL   string
	Votes, Wins, Reward int64
	Best                *FestivalPin
}

type FestivalPage struct {
	ID, Limit, Offset int32
	Sort              string
}

type PinFestivals struct {
	ActiveIDs       []int32
	ClosedIDs       []int32
	WithdrawableIDs []int32
}

// ApplyParticipation derives the public quota from the stored submission and result data.
func (v *Quota) ApplyParticipation(used int32, open, eligible bool) {
	v.Remaining = 0
	v.Status = "none"
	if used > 0 {
		v.Status = "participated"
	}
	if v.Place == 1 {
		v.Status = "won"
	}
	if open {
		v.Remaining = MaxEntries - used
	}
	v.CanSubmit = eligible && v.Remaining > 0
}

type FestivalDetails struct {
	Festival      Festival
	Leaderboard   []Rank
	Participation *Quota
}
