package grpcapi

import (
	"fmt"
	"time"

	date "2026_2_PinPals/gen/google/type/date"
)

// TimeFromDate converts a complete protobuf date to midnight UTC.
// An absent date is returned as the zero time.
func TimeFromDate(value *date.Date) (time.Time, error) {
	if value == nil {
		return time.Time{}, nil
	}
	if value.GetYear() < 1 || value.GetMonth() < 1 || value.GetMonth() > 12 || value.GetDay() < 1 || value.GetDay() > 31 {
		return time.Time{}, fmt.Errorf("invalid date")
	}
	result := time.Date(int(value.GetYear()), time.Month(value.GetMonth()), int(value.GetDay()), 0, 0, 0, 0, time.UTC)
	if result.Year() != int(value.GetYear()) || int(result.Month()) != int(value.GetMonth()) || result.Day() != int(value.GetDay()) {
		return time.Time{}, fmt.Errorf("invalid date")
	}
	return result, nil
}

// DateFromTime returns the UTC calendar date, or nil for the zero time.
func DateFromTime(value time.Time) *date.Date {
	if value.IsZero() {
		return nil
	}
	value = value.UTC()
	return &date.Date{Year: int32(value.Year()), Month: int32(value.Month()), Day: int32(value.Day())}
}
