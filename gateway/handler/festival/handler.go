package festival

import (
	"context"
	"net/http"
	"strconv"

	dto "2026_2_PinPals/gateway/dto/festival"
	"2026_2_PinPals/gateway/handler"
	pb "2026_2_PinPals/gen/festival/v1"
	"2026_2_PinPals/pkg/httpx"
	"2026_2_PinPals/pkg/images"

	"google.golang.org/grpc"
	ts "google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	client pb.FestivalServiceClient
	rpc    handler.RPC
	base   string
}

func Register(mux *http.ServeMux, client pb.FestivalServiceClient, rpc handler.RPC, base string) {
	h := Handler{client, rpc, base}
	mux.HandleFunc("GET /api/v1/pins/{id}/festivals", withID(h.pinFestivals))
	mux.HandleFunc("GET /api/v1/festivals", h.list)
	mux.HandleFunc("GET /api/v1/festivals/me", h.me)
	mux.HandleFunc("GET /api/v1/festivals/{id}", withID(h.get))
	mux.HandleFunc("GET /api/v1/festivals/{id}/pins", withID(h.pins))
	mux.HandleFunc("GET /api/v1/festivals/{id}/leaderboard", withID(h.board))
	mux.HandleFunc("GET /api/v1/festivals/{id}/remaining", withID(h.remaining))
	mux.HandleFunc("POST /api/v1/festivals/{id}/pins", withID(h.submit))
	mux.HandleFunc("DELETE /api/v1/festivals/{id}/pins/{pin}", withID(h.withdraw))
	mux.HandleFunc("PUT /api/v1/festivals/{id}/pins/{pin}/vote", withID(h.vote))
	mux.HandleFunc("DELETE /api/v1/festivals/{id}/pins/{pin}/vote", withID(h.vote))
	mux.HandleFunc("POST /api/v1/admin/festivals", h.create)
	mux.HandleFunc("POST /api/v1/admin/festivals/{id}/close", withID(h.close))
}

func withID(next func(http.ResponseWriter, *http.Request, int32)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
		if err != nil || id < 1 {
			httpx.WriteError(w, 400, "некорректный id")
			return
		}
		next(w, r, int32(id))
	}
}

func page(w http.ResponseWriter, r *http.Request, id int32) *pb.PageRequest {
	q := r.URL.Query()
	v := &pb.PageRequest{Id: id, Sort: q.Get("sort")}
	for key, dest := range map[string]*int32{"limit": &v.Limit, "offset": &v.Offset} {
		if !q.Has(key) {
			continue
		}
		n, err := strconv.ParseInt(q.Get(key), 10, 32)
		if err != nil || n < 0 || key == "limit" && (n < 1 || n > 100) {
			httpx.WriteError(w, 400, "некорректный "+key)
			return nil
		}
		*dest = int32(n)
	}
	return v
}

func call[Q, R any](h Handler, w http.ResponseWriter, r *http.Request, q *Q, invoke func(context.Context, *Q, ...grpc.CallOption) (*R, error)) (*R, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	return handler.CallRPC(h.rpc, w, r, q, func(ctx context.Context, v *Q) (*R, error) { return invoke(ctx, v) })
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	var q dto.CreateRequest
	if httpx.DecodeJSON(w, r, &q) != nil {
		return
	}
	if q.EndsAt.IsZero() {
		httpx.WriteError(w, 400, "проверьте название и дату завершения")
		return
	}
	v, ok := call(h, w, r, &pb.CreateRequest{Name: q.Name, Description: q.Description, EndsAt: ts.New(q.EndsAt)}, h.client.Create)
	if ok {
		httpx.WriteJSON(w, 201, festivalDTO(v))
	}
}

func (h Handler) close(w http.ResponseWriter, r *http.Request, id int32) {
	v, ok := call(h, w, r, &pb.IdRequest{Id: id}, h.client.Close)
	if ok {
		httpx.WriteJSON(w, 200, festivalDTO(v))
	}
}

func (h Handler) me(w http.ResponseWriter, r *http.Request) {
	v, ok := call(h, w, r, &pb.MeRequest{}, h.client.Me)
	if ok {
		httpx.WriteJSON(w, 200, dto.Profile{IsAdmin: v.IsAdmin, Coins: v.Coins, Wins: v.Wins})
	}
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	q := page(w, r, 0)
	if q == nil {
		return
	}
	v, ok := call(h, w, r, &pb.ListRequest{Status: r.URL.Query().Get("status"), Limit: q.Limit, Offset: q.Offset}, h.client.List)
	if !ok {
		return
	}
	out := dto.ListResponse{Festivals: make([]dto.Festival, 0, len(v.Festivals))}
	for _, f := range v.Festivals {
		out.Festivals = append(out.Festivals, festivalDTO(f))
	}
	httpx.WriteJSON(w, 200, out)
}

func (h Handler) get(w http.ResponseWriter, r *http.Request, id int32) {
	v, ok := call(h, w, r, &pb.IdRequest{Id: id}, h.client.Get)
	if ok {
		httpx.WriteJSON(w, 200, dto.Details{Festival: festivalDTO(v.Festival), Participation: quotaDTO(v.Participation), Leaderboard: h.ranks(v.Leaderboard), Notice: v.Notice})
	}
}

func (h Handler) remaining(w http.ResponseWriter, r *http.Request, id int32) {
	v, ok := call(h, w, r, &pb.IdRequest{Id: id}, h.client.Remaining)
	if ok {
		httpx.WriteJSON(w, 200, quotaDTO(v))
	}
}

func (h Handler) pins(w http.ResponseWriter, r *http.Request, id int32) {
	q := page(w, r, id)
	if q == nil {
		return
	}
	v, ok := call(h, w, r, q, h.client.Pins)
	if !ok {
		return
	}
	out := dto.PinsResponse{Pins: make([]dto.Pin, 0, len(v.Pins))}
	for _, pin := range v.Pins {
		out.Pins = append(out.Pins, *h.pin(pin))
	}
	httpx.WriteJSON(w, 200, out)
}

func (h Handler) board(w http.ResponseWriter, r *http.Request, id int32) {
	q := page(w, r, id)
	if q == nil {
		return
	}
	v, ok := call(h, w, r, q, h.client.Leaderboard)
	if ok {
		httpx.WriteJSON(w, 200, dto.BoardResponse{Leaderboard: h.ranks(v.Leaderboard)})
	}
}

func (h Handler) submit(w http.ResponseWriter, r *http.Request, id int32) {
	var q dto.EntryRequest
	if httpx.DecodeJSON(w, r, &q) != nil {
		return
	}
	if q.PinID < 1 {
		httpx.WriteError(w, 400, "укажите pin_id")
		return
	}
	v, ok := call(h, w, r, &pb.EntryRequest{Id: id, PinId: q.PinID}, h.client.Submit)
	if ok {
		httpx.WriteJSON(w, 201, quotaDTO(v))
	}
}

func (h Handler) vote(w http.ResponseWriter, r *http.Request, id int32) {
	pin, err := strconv.ParseInt(r.PathValue("pin"), 10, 32)
	if err != nil || pin < 1 {
		httpx.WriteError(w, 400, "некорректный pin_id")
		return
	}
	_, ok := call(h, w, r, &pb.VoteRequest{Id: id, PinId: int32(pin), Active: r.Method == http.MethodPut}, h.client.Vote)
	if ok {
		w.WriteHeader(204)
	}
}

func (h Handler) withdraw(w http.ResponseWriter, r *http.Request, id int32) {
	pin, err := strconv.ParseInt(r.PathValue("pin"), 10, 32)
	if err != nil || pin < 1 {
		httpx.WriteError(w, 400, "некорректный pin_id")
		return
	}
	_, ok := call(h, w, r, &pb.EntryRequest{Id: id, PinId: int32(pin)}, h.client.Withdraw)
	if ok {
		w.WriteHeader(204)
	}
}

func festivalDTO(v *pb.Festival) dto.Festival {
	f := dto.Festival{ID: v.Id, Name: v.Name, Description: v.Description, CreatedAt: v.CreatedAt.AsTime(), EndsAt: v.EndsAt.AsTime(), Closed: v.ClosedAt != nil}
	if f.Closed {
		t := v.ClosedAt.AsTime()
		f.ClosedAt = &t
	}
	return f
}

func quotaDTO(v *pb.Quota) *dto.Quota {
	if v == nil {
		return nil
	}
	return &dto.Quota{Remaining: v.Remaining, CanSubmit: v.CanSubmit, EligibleAt: v.EligibleAt.AsTime(), Status: v.Status, Place: v.Place, Reward: v.Reward}
}

func (h Handler) pin(p *pb.Pin) *dto.Pin {
	if p == nil {
		return nil
	}
	return &dto.Pin{PinID: p.PinId, AuthorID: p.AuthorId, Name: p.Name, Author: p.Author, ImageURL: images.PublicURL(h.base, p.ImageUrl), AvatarURL: images.PublicURL(h.base, p.AvatarUrl), PublishedAt: p.PublishedAt.AsTime(), Likes: p.Likes, Votes: p.Votes, Voted: p.Voted}
}

func (h Handler) ranks(rows []*pb.Rank) []dto.Rank {
	out := make([]dto.Rank, 0, len(rows))
	for _, v := range rows {
		out = append(out, dto.Rank{Place: v.Place, AuthorID: v.AuthorId, Author: v.Author, AvatarURL: images.PublicURL(h.base, v.AvatarUrl), Votes: v.Votes, Wins: v.Wins, Reward: v.Reward, BestPin: h.pin(v.BestPin)})
	}
	return out
}

func (h Handler) pinFestivals(w http.ResponseWriter, r *http.Request, id int32) {
	req := &pb.PinFestivalsRequest{PinId: id}
	q := r.URL.Query()
	if q.Has("festival_id") {
		n, err := strconv.ParseInt(q.Get("festival_id"), 10, 32)
		if err != nil || n < 1 || len(q["festival_id"]) != 1 {
			httpx.WriteError(w, 400, "некорректный festival_id")
			return
		}
		fid := int32(n)
		req.FestivalId = &fid
	}
	v, ok := call(h, w, r, req, h.client.PinFestivals)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.PinFestivals{
		Participating: len(v.ActiveIds) > 0,
		ActiveIDs:     append([]int32{}, v.ActiveIds...),
		ClosedIDs:     append([]int32{}, v.ClosedIds...),
		WithdrawableIDs: append([]int32{}, v.WithdrawableIds...),
	})
}
