package dto

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func timestampToTime(value *timestamppb.Timestamp) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.AsTime()
}

func dateToTime(value interface {
	GetYear() int32
	GetMonth() int32
	GetDay() int32
}) time.Time {
	if value == nil || value.GetYear() < 1 || value.GetMonth() < 1 || value.GetDay() < 1 {
		return time.Time{}
	}
	return time.Date(int(value.GetYear()), time.Month(value.GetMonth()), int(value.GetDay()), 0, 0, 0, 0, time.UTC)
}

func CloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}
