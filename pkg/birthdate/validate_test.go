package birthdate

import (
	"testing"
	"time"
)

func TestCalendarBoundaries(t *testing.T) {
	for _, tc := range []struct {
		birth, now string
		want       error
	}{
		{"2026-03-01", "2026-03-01", nil},
		{"2026-03-02", "2026-03-01", ErrFuture},
		{"1900-03-02", "2026-03-01", nil},
		{"1900-03-01", "2026-03-01", ErrTooOld},
		{"1904-02-29", "2030-02-28", nil},
		{"1904-02-29", "2030-03-01", ErrTooOld},
	} {
		birth, err := time.Parse(time.DateOnly, tc.birth)
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.Parse(time.DateOnly, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := Validate(birth, now); got != tc.want {
			t.Errorf("%s on %s: %v, want %v", tc.birth, tc.now, got, tc.want)
		}
	}
}
