// Учебный стенд ДЗ 3: тонкий HTTP-слой над существующим pin-репозиторием.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"2026_2_PinPals/internal/db"
	pinservice "2026_2_PinPals/requests/pin-service"
)

const requestTimeout = 5 * time.Second // > statement_timeout (3s) > lock_timeout (1s)

var httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "app_http_requests_total",
	Help: "Number of HTTP requests",
}, []string{"method", "status"})

type app struct {
	pool *pgxpool.Pool
	pins *pinservice.Repository
}

type createPinRequest struct {
	Name        string   `json:"name"`
	ImageURL    string   `json:"image_url"`
	Description *string  `json:"description"`
	Tags        []string `json:"tags"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, db.ConfigFromEnv("pin-service"))
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	a := &app{pool: pool, pins: pinservice.NewRepository(pool)}
	registerPoolMetrics(pool)

	api := http.NewServeMux()
	api.HandleFunc("GET /healthz", a.health)
	api.HandleFunc("GET /pins", a.listPins)
	api.HandleFunc("POST /pins", a.createPin)
	api.HandleFunc("DELETE /pins/{id}", a.deletePin)
	api.HandleFunc("GET /tags", a.searchTags)
	if os.Getenv("DEBUG_ENDPOINTS") == "1" { // только для стенда!
		api.HandleFunc("GET /debug/sleep", a.debugSleep)
		api.HandleFunc("GET /debug/heavy", a.debugHeavy)
	}

	root := http.NewServeMux()
	root.Handle("GET /metrics", promhttp.Handler()) // скрейпы Prometheus не считаем в RPS
	root.Handle("/", instrument(api))

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Println("listening on :8080")
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// ---------- middleware и метрики ----------

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()

		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r.WithContext(ctx))
		httpRequests.WithLabelValues(r.Method, strconv.Itoa(sw.status)).Inc()
	})
}

func registerPoolMetrics(pool *pgxpool.Pool) {
	gauge := func(name, help string, f func() float64) {
		promauto.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, f)
	}
	gauge("app_db_pool_acquired_conns", "Connections in use", func() float64 { return float64(pool.Stat().AcquiredConns()) })
	gauge("app_db_pool_idle_conns", "Idle connections", func() float64 { return float64(pool.Stat().IdleConns()) })
	gauge("app_db_pool_total_conns", "Total connections", func() float64 { return float64(pool.Stat().TotalConns()) })
	gauge("app_db_pool_max_conns", "Pool max size", func() float64 { return float64(pool.Stat().MaxConns()) })
	gauge("app_db_pool_empty_acquire_total", "Acquires that had to wait for a free connection", func() float64 { return float64(pool.Stat().EmptyAcquireCount()) })
}

// ---------- обработчики ----------

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	var user, stmt, lock string
	err := a.pool.QueryRow(r.Context(),
		`SELECT current_user, current_setting('statement_timeout'), current_setting('lock_timeout')`,
	).Scan(&user, &stmt, &lock)
	if err != nil {
		writeDBError(w, err)
		return
	}
	st := a.pool.Stat()
	writeJSON(w, http.StatusOK, map[string]any{
		"db_user":           user,
		"statement_timeout": stmt,
		"lock_timeout":      lock,
		"pool_max":          st.MaxConns(),
		"pool_total":        st.TotalConns(),
		"pool_acquired":     st.AcquiredConns(),
		"pool_idle":         st.IdleConns(),
	})
}

func (a *app) listPins(w http.ResponseWriter, r *http.Request) {
	limit, ok := intParam(r, "limit", 20)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit")
		return
	}
	pins, hasNext, err := a.pins.List(r.Context(), limit, nil)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pins": pins, "has_next": hasNext})
}

func (a *app) createPin(w http.ResponseWriter, r *http.Request) {
	var req createPinRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in := pinservice.CreatePinInput{
		Name:        req.Name,
		ImageURL:    req.ImageURL,
		Description: req.Description,
		Tags:        req.Tags,
	}
	// СТЕНД: в настоящем сервисе id берётся из сессии, а не из заголовка
	creatorID, ok := intHeader(r, "X-User-Id", 1)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid X-User-Id")
		return
	}
	pin, err := a.pins.Create(r.Context(), creatorID, in)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, pin)
}

func (a *app) deletePin(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := a.pins.Delete(r.Context(), id); err != nil {
		writeRepoError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) searchTags(w http.ResponseWriter, r *http.Request) {
	limit, ok := intParam(r, "limit", 10)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit")
		return
	}
	tags, err := a.pins.SearchTags(r.Context(), r.URL.Query().Get("prefix"), limit)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tags)
}

// debugSleep: намеренно долгий запрос для проверки statement_timeout и пула.
func (a *app) debugSleep(w http.ResponseWriter, r *http.Request) {
	sec, err := strconv.ParseFloat(r.URL.Query().Get("sec"), 64)
	if err != nil || sec < 0 || sec > 30 {
		writeError(w, http.StatusBadRequest, "sec must be in [0, 30]")
		return
	}
	if _, err := a.pool.Exec(r.Context(), `SELECT pg_sleep($1)`, sec); err != nil {
		writeDBError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slept": sec})
}

// debugHeavy: «тяжёлый» запрос для медленного лога и auto_explain.
func (a *app) debugHeavy(w http.ResponseWriter, r *http.Request) {
	n, ok := intParam(r, "n", 3_000_000)
	if !ok || n > 20_000_000 {
		writeError(w, http.StatusBadRequest, "invalid n")
		return
	}
	var cnt int64
	err := a.pool.QueryRow(r.Context(),
		`SELECT count(*) FROM generate_series(1, $1::int) AS g JOIN pin AS p ON p.pin_id = (g % 2) + 1`, n,
	).Scan(&cnt)
	if err != nil {
		writeDBError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": cnt})
}

// ---------- ответы и ошибки ----------

func writeRepoError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pinservice.ErrInvalidInput), errors.Is(err, pinservice.ErrInvalidLimit):
		writeError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, pinservice.ErrPinNotFound), errors.Is(err, pinservice.ErrTagNotFound):
		writeError(w, http.StatusNotFound, "not found")
	default:
		writeDBError(w, err)
	}
}

// writeDBError переводит ошибки таймаутов PostgreSQL и контекста в понятные HTTP-ответы.
func writeDBError(w http.ResponseWriter, err error) {
	switch {
	case db.IsLockTimeout(err):
		log.Printf("lock timeout: %v", err)
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusConflict, "resource is busy, retry later")
	case db.IsStatementTimeout(err):
		log.Printf("statement timeout: %v", err)
		writeError(w, http.StatusGatewayTimeout, "query took too long")
	case db.IsIdleTxTimeout(err):
		log.Printf("idle in transaction timeout: %v", err)
		writeError(w, http.StatusServiceUnavailable, "transaction expired")
	case db.IsContextTimeout(err):
		log.Printf("request timeout (slow query or no free connection in pool): %v", err)
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "service is busy")
	case errors.Is(err, context.Canceled):
		// клиент ушёл - отвечать некому
	default:
		log.Printf("db error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func intParam(r *http.Request, name string, def int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.Atoi(raw)
	return v, err == nil
}

func intHeader(r *http.Request, name string, def int) (int, bool) {
	raw := r.Header.Get(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.Atoi(raw)
	return v, err == nil && v > 0
}
