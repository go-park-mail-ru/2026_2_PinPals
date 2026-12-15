package grpc

import (
	"fmt"
	"time"

	date "2026_2_PinPals/gen/google/type/date"
)

func timeFromDate(value *date.Date) (time.Time, error) {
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

func dateFromTime(value time.Time) *date.Date {
	if value.IsZero() {
		return nil
	}
	value = value.UTC()
	return &date.Date{Year: int32(value.Year()), Month: int32(value.Month()), Day: int32(value.Day())}
}
