package handler

import (
	"time"

	date "2026_2_PinPals/gen/google/type/date"
)

func ParseBirthDate(value string) (*date.Date, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, value)
	}
	if err != nil {
		return nil, err
	}

	return &date.Date{
		Year:  int32(parsed.Year()),
		Month: int32(parsed.Month()),
		Day:   int32(parsed.Day()),
	}, nil
}
