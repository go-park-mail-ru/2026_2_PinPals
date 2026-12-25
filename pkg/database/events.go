package database

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Events multiplexes one dedicated LISTEN connection across all local streams.
// Payloads contain only recipient and row IDs. Repositories check access on read.
type Events struct {
	mu    sync.Mutex
	ready bool
	users map[int]map[chan int64]struct{}
}

func Listen(pool *pgxpool.Pool, channel string) (*Events, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Events{users: make(map[int]map[chan int64]struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			err := e.receive(ctx, pool, channel)
			e.disconnect()
			if ctx.Err() != nil {
				return
			}
			slog.Warn("restarting event listener", "channel", channel, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
	return e, func() { cancel(); <-done }
}

func (e *Events) receive(ctx context.Context, pool *pgxpool.Pool, channel string) error {
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	// PostgreSQL does not accept bind parameters for LISTEN identifiers.
	var query string
	switch channel {
	case "chat_events":
		query = "LISTEN chat_events"
	case "social_events":
		query = "LISTEN social_events"
	default:
		return errors.New("unknown event channel")
	}
	if _, err = conn.Exec(ctx, query); err != nil {
		return err
	}
	e.mu.Lock()
	e.ready = true
	e.mu.Unlock()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		a, b, ok := strings.Cut(n.Payload, ":")
		if !ok {
			continue
		}
		uid, err := strconv.Atoi(a)
		if err != nil {
			continue
		}
		id, err := strconv.ParseInt(b, 10, 64)
		if err == nil {
			e.publish(uid, id)
		}
	}
}

func (e *Events) publish(uid int, id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.users[uid] {
		select {
		case ch <- id:
		default:
			delete(e.users[uid], ch)
			close(ch)
		}
	}
}

func (e *Events) disconnect() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ready = false
	for _, subs := range e.users {
		for ch := range subs {
			close(ch)
		}
	}
	clear(e.users)
}

func (e *Events) Subscribe(uid int) (<-chan int64, func(), error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.ready {
		return nil, nil, errors.New("listener unavailable")
	}
	if e.users[uid] == nil {
		e.users[uid] = make(map[chan int64]struct{})
	}
	ch := make(chan int64, 64)
	e.users[uid][ch] = struct{}{}
	return ch, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.users[uid], ch)
		if len(e.users[uid]) == 0 {
			delete(e.users, uid)
		}
	}, nil
}
