// Package validate - простые проверки внешних данных (длина, формат, допустимые значения).
// Валидация ДОПОЛНЯЕТ параметризацию SQL, но не заменяет её.
package validate

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var userTagRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

// Text проверяет: корректный UTF-8, нет NUL-байта (PostgreSQL его не принимает), длина в символах.
func Text(s string, minRunes, maxRunes int) bool {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return false
	}
	n := utf8.RuneCountInString(s)
	return n >= minRunes && n <= maxRunes
}

// Name - непустая после обрезки пробелов строка длиной до maxRunes символов.
func Name(s string, maxRunes int) bool {
	return Text(strings.TrimSpace(s), 1, maxRunes)
}

// UserTag - только латиница, цифры и подчёркивание, 3..32 символа.
func UserTag(s string) bool {
	return userTagRe.MatchString(s)
}

// HTTPURL - абсолютная ссылка http/https ограниченной длины.
func HTTPURL(s string, maxLen int) bool {
	if len(s) == 0 || len(s) > maxLen || !Text(s, 1, maxLen) {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// EscapeLike экранирует спецсимволы шаблона LIKE (\ % _), чтобы пользовательская
// строка искалась как обычный текст. Использовать вместе с ESCAPE '\' в SQL.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
