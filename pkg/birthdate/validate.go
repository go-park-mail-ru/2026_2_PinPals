package birthdate

import (
	"errors"
	"time"
)

var ErrFuture = errors.New("future_date")
var ErrTooOld = errors.New("maximum_age_125")

// Validate compares calendar dates. The entire year before the 126th birthday is valid.
func Validate(d, now time.Time) error {
	now = now.UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if d.After(today) {
		return ErrFuture
	}
	if !d.AddDate(126, 0, 0).After(today) {
		return ErrTooOld
	}
	return nil
}
