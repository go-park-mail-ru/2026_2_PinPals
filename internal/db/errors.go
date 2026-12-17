package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Коды SQLSTATE: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	codeQueryCanceled    = "57014" // statement_timeout (и отмена запроса)
	codeLockNotAvailable = "55P03" // lock_timeout
	codeIdleInTxTimeout  = "25P03" // idle_in_transaction_session_timeout
)

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// IsStatementTimeout - запрос прерван по statement_timeout.
func IsStatementTimeout(err error) bool { return pgCode(err) == codeQueryCanceled }

// IsLockTimeout - не дождались блокировки за lock_timeout.
func IsLockTimeout(err error) bool { return pgCode(err) == codeLockNotAvailable }

// IsIdleTxTimeout - транзакцию закрыли за простой.
func IsIdleTxTimeout(err error) bool { return pgCode(err) == codeIdleInTxTimeout }

// IsContextTimeout - истёк контекст приложения (в том числе ожидание свободного соединения в пуле).
func IsContextTimeout(err error) bool { return errors.Is(err, context.DeadlineExceeded) }
