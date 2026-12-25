package festival

import "time"

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields models.go

type CreateRequest struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	EndsAt      time.Time `json:"ends_at"`
}

type EntryRequest struct {
	PinID int32 `json:"pin_id"`
}

type Festival struct {
	ID          int32      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	CreatedAt   time.Time  `json:"created_at"`
	EndsAt      time.Time  `json:"ends_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	Closed      bool       `json:"closed"`
}

type Profile struct {
	IsAdmin bool  `json:"is_admin"`
	Coins   int64 `json:"coins"`
	Wins    int64 `json:"wins"`
}

type Quota struct {
	Remaining  int32     `json:"remaining"`
	EligibleAt time.Time `json:"eligible_at"`
	CanSubmit  bool      `json:"can_submit"`
	Status     string    `json:"status"`
	Place      int64     `json:"place"`
	Reward     int64     `json:"reward"`
}

type Pin struct {
	PinID       int32     `json:"pin_id"`
	AuthorID    int32     `json:"author_id"`
	Name        string    `json:"name"`
	ImageURL    string    `json:"image_url"`
	PublishedAt time.Time `json:"published_at"`
	Likes       int64     `json:"likes"`
	Votes       int64     `json:"votes"`
	Voted       bool      `json:"voted"`
	Author      string    `json:"author"`
	AvatarURL   string    `json:"avatar_url"`
}

type Rank struct {
	Place     int64  `json:"place"`
	AuthorID  int32  `json:"author_id"`
	Author    string `json:"author"`
	AvatarURL string `json:"avatar_url"`
	Votes     int64  `json:"votes"`
	Wins      int64  `json:"wins"`
	Reward    int64  `json:"reward"`
	BestPin   *Pin   `json:"best_pin"`
}

type ListResponse struct {
	Festivals []Festival `json:"festivals"`
}

type PinsResponse struct {
	Pins []Pin `json:"pins"`
}

type BoardResponse struct {
	Leaderboard []Rank `json:"leaderboard"`
}

type Details struct {
	Festival      Festival `json:"festival"`
	Notice        string   `json:"notice"`
	Leaderboard   []Rank   `json:"leaderboard"`
	Participation *Quota   `json:"participation"`
}

type PinFestivals struct {
	Participating   bool    `json:"participating"`
	ActiveIDs       []int32 `json:"active_ids"`
	ClosedIDs       []int32 `json:"closed_ids"`
	WithdrawableIDs []int32 `json:"withdrawable_ids"`
}
