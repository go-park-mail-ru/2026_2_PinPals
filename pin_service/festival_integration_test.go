package pin_service_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"2026_2_PinPals/gateway/handler"
	web "2026_2_PinPals/gateway/handler/festival"
	pb "2026_2_PinPals/gen/festival/v1"
	delivery "2026_2_PinPals/pin_service/delivery/grpc"
	"2026_2_PinPals/pin_service/repository"
	"2026_2_PinPals/pin_service/usecase"
	"2026_2_PinPals/pkg/middleware"
	social "2026_2_PinPals/social_service/repository"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestFestivalLifecycle(t *testing.T) {
	dsn := os.Getenv("FESTIVAL_TEST_DSN")
	if dsn == "" {
		t.Skip("set FESTIVAL_TEST_DSN to run PostgreSQL integration test")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("festival_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer pool.Close()
	exec := func(sql string) { t.Helper(); _, err := pool.Exec(ctx, sql); require.NoError(t, err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	for _, file := range []string{"001_functions", "002_user", "004_pin", "007_pin-like", "012_subscription", "018_social", "019_social_integrity", "020_festivals", "022_festival_ranking"} {
		b, e := os.ReadFile("../db/migrations/" + file + ".sql")
		require.NoError(t, e)
		exec(strings.Split(string(b), "---- create above")[0])
	}
	exec(`INSERT INTO "user"(name,user_tag,birth_date,created_at,is_admin)
SELECT 'author'||n,'tag'||n,'2000-01-01',now()-CASE WHEN n=4 THEN interval '1 minute' ELSE interval '2 days' END,n=1 FROM generate_series(1,4)n;
INSERT INTO pin(creator_id,image_url,name) SELECT CASE WHEN n<=6 THEN 2 WHEN n=7 THEN 3 ELSE 4 END,n||'.jpg','pin'||n FROM generate_series(1,8)n;`)
	repo := repository.NewRepository(pool)
	tokens := middleware.NewTokenManager([]byte("01234567890123456789012345678901"), 3600)
	lis := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterFestivalServiceServer(server, &delivery.FestivalServer{Service: usecase.NewFestivals(repo), Tokens: tokens})
	go func() { _ = server.Serve(lis) }()
	defer server.Stop()
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
	require.NoError(t, err)
	defer conn.Close()
	mux := http.NewServeMux()
	web.Register(mux, pb.NewFestivalServiceClient(conn), handler.RPC{Logger: slog.Default()}, "https://test.local")
	request := func(uid int, method, path, body string, want int) string {
		t.Helper()
		if !strings.HasPrefix(path, "/") {
			path = "/api/v1/" + path
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if uid > 0 {
			token, e := tokens.Issue(uid)
			require.NoError(t, e)
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		require.Equal(t, want, w.Code, w.Body.String())
		return w.Body.String()
	}
	create := fmt.Sprintf(`{"name":"Art","ends_at":"%s"}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	request(2, "POST", "admin/festivals", create, 403)
	request(1, "POST", "admin/festivals", create, 201)
	const root = "festivals/1"
	const membership = "pins/1/festivals"
	request(0, "GET", "/admin/festivals", "", 404)
	request(0, "GET", membership+"?festival_id=0", "", 400)
	request(0, "GET", "pins/999/festivals", "", 404)
	require.JSONEq(t, `{"participating":false,"active_ids":[],"closed_ids":[],"withdrawable_ids":[]}`, request(0, "GET", membership, "", 200))
	request(0, "POST", root+"/pins", `{"pin_id":1}`, 401)
	request(4, "POST", root+"/pins", `{"pin_id":8}`, 403)
	request(3, "POST", root+"/pins", `{"pin_id":1}`, 404)
	request(2, "POST", root+"/pins", `{"pin_id":1}`, 201)
	request(2, "POST", root+"/pins", `{"pin_id":1}`, 409)
	request(3, "POST", root+"/pins", `{"pin_id":7}`, 201)
	require.JSONEq(t, `{"participating":true,"active_ids":[1],"closed_ids":[],"withdrawable_ids":[]}`, request(0, "GET", membership+"?festival_id=1", "", 200))
	require.JSONEq(t, `{"participating":false,"active_ids":[],"closed_ids":[],"withdrawable_ids":[]}`, request(0, "GET", membership+"?festival_id=2", "", 200))
	// withdrawable_ids depends on the viewer: the author and the administrator may withdraw.
	const active = `{"participating":true,"active_ids":[1],"closed_ids":[],"withdrawable_ids":%s}`
	require.JSONEq(t, fmt.Sprintf(active, "[1]"), request(2, "GET", membership, "", 200))
	require.JSONEq(t, fmt.Sprintf(active, "[1]"), request(1, "GET", membership, "", 200))
	require.JSONEq(t, fmt.Sprintf(active, "[]"), request(3, "GET", membership, "", 200))
	results := make(chan error, 5)
	for i := int32(2); i <= 6; i++ {
		go func() { _, e := repo.Submit(ctx, 1, i, 2); results <- e }()
	}
	success := 0
	for range 5 {
		if <-results == nil {
			success++
		}
	}
	require.Equal(t, 4, success)
	require.Contains(t, request(2, "GET", root+"/remaining", "", 200), `"remaining":0`)
	vote := root + "/pins/1/vote"
	request(2, "PUT", vote, "", 403)
	request(3, "PUT", vote, "", 204)
	request(3, "DELETE", vote, "", 204)
	for range 2 {
		request(3, "PUT", vote, "", 204)
	}
	exec("INSERT INTO pin_like(liker_id,pin_id) VALUES(1,7)")
	require.Contains(t, request(3, "GET", root+"/pins?sort=likes&limit=1", "", 200), `"pin_id":7`)
	require.Contains(t, request(3, "GET", root+"/leaderboard", "", 200), `"votes":1`)
	exec("INSERT INTO festival_vote SELECT 1,min(pin_id),3 FROM festival_entry WHERE festival_id=1 AND author_id=2 AND pin_id<>1")
	require.Contains(t, request(0, "GET", root+"/leaderboard?limit=1", "", 200), `"votes":2`)
	request(2, "POST", "admin/festivals/1/close", "", 403)
	for range 2 {
		request(1, "POST", "admin/festivals/1/close", "", 200)
	}
	require.JSONEq(t, `{"participating":false,"active_ids":[],"closed_ids":[1],"withdrawable_ids":[]}`, request(0, "GET", membership, "", 200))
	require.Contains(t, request(2, "GET", membership, "", 200), `"withdrawable_ids":[]`)
	require.Contains(t, request(1, "GET", membership, "", 200), `"withdrawable_ids":[]`)
	request(3, "DELETE", vote, "", 409)
	request(2, "POST", root+"/pins", `{"pin_id":6}`, 409)
	require.JSONEq(t, `{"is_admin":false,"wins":1,"coins":25}`, request(2, "GET", "festivals/me", "", 200))
	require.JSONEq(t, `{"is_admin":false,"wins":0,"coins":24}`, request(3, "GET", "festivals/me", "", 200))
	exec("DELETE FROM pin_like")
	require.Contains(t, request(0, "GET", root+"/pins?sort=likes", "", 200), `"likes":1`)
	require.Contains(t, request(2, "GET", root, "", 200), `"status":"won"`)
	exec("INSERT INTO pin_comment(pin_id,author_id,body) VALUES(1,3,'test')")
	comments := social.NewPostgres(pool)
	require.NoError(t, comments.DeleteComment(ctx, 2, 1))
	exec("INSERT INTO pin_comment(pin_id,author_id,body) VALUES(1,3,'second')")
	require.Error(t, comments.DeleteComment(ctx, 4, 2))
	require.NoError(t, comments.DeleteComment(ctx, 1, 2))
	pins := usecase.NewService(repo)
	_, err = pins.Delete(ctx, 3, 1)
	require.Error(t, err)
	_, err = pins.Delete(ctx, 1, 1)
	require.NoError(t, err)
	request(0, "GET", membership, "", 404)
	require.Contains(t, request(0, "GET", root, "", 200), `"best_pin":null`)
	exec(`INSERT INTO festival(name,admin_id,created_at,ends_at) VALUES('timer',1,now()-interval '2 hours',now()-interval '1 hour')`)
	exec(`INSERT INTO "user"(name,user_tag,birth_date,created_at)
SELECT 'u'||n,'u'||n,'1990-01-01',now()-interval '3 days' FROM generate_series(5,30)n;
INSERT INTO pin(creator_id,image_url,name) SELECT n,'extra'||n||'.jpg','n'||n FROM generate_series(5,30)n ORDER BY n;
INSERT INTO festival_entry(festival_id,pin_id,author_id,submitted_at)
SELECT 2,pin_id,creator_id,now()-interval '90 minutes' FROM pin WHERE creator_id>=5;`)
	// These reads must never settle an expired festival, even before the next timer tick.
	for _, path := range []string{"festivals", "festivals/me", "festivals/2/pins", "festivals/2/leaderboard", "festivals/2/pins?offset=100", "festivals/2/leaderboard?offset=100"} {
		request(5, "GET", path, "", 200)
	}
	for _, path := range []string{"festivals/999/pins", "festivals/999/leaderboard"} {
		request(0, "GET", path, "", 404)
	}
	request(2, "POST", "festivals/2/pins", `{"pin_id":2}`, 409)
	request(2, "PUT", "festivals/2/pins/9/vote", "", 409)
	request(2, "DELETE", "festivals/2/pins/9/vote", "", 409)
	var pending bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT closed_at IS NULL AND NOT EXISTS(SELECT FROM festival_result WHERE festival_id=2) FROM festival WHERE id=2`).Scan(&pending))
	require.True(t, pending)
	require.NoError(t, repo.SettleDue(ctx))
	require.Contains(t, request(29, "GET", "festivals/2/remaining", "", 200), `"reward":1`)
	require.Contains(t, request(30, "GET", "festivals/2/remaining", "", 200), `"reward":0`)
	require.Contains(t, request(30, "GET", "festivals/2/remaining", "", 200), `"place":26`)
	require.Contains(t, request(0, "GET", "festivals?status=closed", "", 200), `"name":"timer"`)

	// The higher author ID owns the earlier pin. Equal timestamps must not favor the lower user ID.
	exec(`INSERT INTO festival(name,admin_id,ends_at) VALUES('tie',1,now()+interval '1 hour');
 INSERT INTO pin(creator_id,image_url,name) VALUES(3,'early.jpg','early'),(2,'late.jpg','late');
 INSERT INTO festival_entry(festival_id,pin_id,author_id,submitted_at)
 SELECT 3,pin_id,creator_id,now() FROM pin WHERE image_url IN ('early.jpg','late.jpg')`)
	for range 2 {
		require.Contains(t, request(0, "GET", "festivals/3/leaderboard?limit=1", "", 200), `"author_id":3`)
		request(1, "POST", "admin/festivals/3/close", "", 200)
	}

	// Withdrawal: the pin leaves the festival with its votes, but stays published.
	exec(`INSERT INTO festival(name,admin_id,ends_at) VALUES('withdraw',1,now()+interval '1 hour')`)
	const own = "festivals/4/pins/2"
	for pin := 2; pin <= 6; pin++ {
		request(2, "POST", "festivals/4/pins", fmt.Sprintf(`{"pin_id":%d}`, pin), 201)
	}
	request(3, "PUT", own+"/vote", "", 204)
	request(0, "DELETE", own, "", 401)
	request(3, "DELETE", own, "", 403)
	request(2, "DELETE", "festivals/4/pins/999", "", 404)
	request(2, "DELETE", "festivals/999/pins/2", "", 404)
	request(2, "DELETE", "festivals/4/pins/abc", "", 400)
	request(2, "DELETE", own, "", 204)
	request(2, "DELETE", own, "", 404)
	require.Contains(t, request(2, "GET", "festivals/4/remaining", "", 200), `"remaining":1`)
	var votes, alive int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM festival_vote WHERE festival_id=4 AND pin_id=2").Scan(&votes))
	require.Zero(t, votes)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM pin WHERE pin_id=2 AND deleted_at IS NULL").Scan(&alive))
	require.Equal(t, 1, alive)
	request(2, "POST", "festivals/4/pins", `{"pin_id":2}`, 201) // the freed slot is usable again
	require.NotContains(t, request(0, "GET", "festivals/4/leaderboard", "", 200), `"votes":1`)
	request(1, "DELETE", own, "", 204) // administrator, foreign pin
	request(1, "POST", "admin/festivals/4/close", "", 200)
	request(2, "DELETE", "festivals/4/pins/3", "", 409)
	request(1, "DELETE", "festivals/4/pins/3", "", 409)
}
