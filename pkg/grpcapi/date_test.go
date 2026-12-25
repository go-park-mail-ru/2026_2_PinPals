package grpcapi

import (
	"testing"
	"time"

	date "2026_2_PinPals/gen/google/type/date"
)

func TestDateConversion(t *testing.T) {
	absent, err := TimeFromDate(nil)
	if err != nil || !absent.IsZero() || DateFromTime(time.Time{}) != nil {
		t.Fatalf("unexpected absent date conversion: %v, %v", absent, err)
	}

	leapDay := &date.Date{Year: 2024, Month: 2, Day: 29}
	got, err := TimeFromDate(leapDay)
	want := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	if err != nil || got != want {
		t.Fatalf("TimeFromDate(%v) = %v, %v, want %v", leapDay, got, err, want)
	}
	if _, err := TimeFromDate(&date.Date{Year: 2023, Month: 2, Day: 29}); err == nil {
		t.Fatal("expected an error for February 29 in a non-leap year")
	}

	local := time.Date(2024, time.March, 1, 0, 30, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	converted := DateFromTime(local)
	if converted.GetYear() != 2024 || converted.GetMonth() != 2 || converted.GetDay() != 29 {
		t.Fatalf("DateFromTime(%v) = %v, want %v", local, converted, leapDay)
	}
}
