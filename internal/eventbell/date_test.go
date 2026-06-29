package eventbell

import (
	"testing"
	"time"
)

func TestYearsElapsedSinceBeforeAndAfterBirthday(t *testing.T) {
	location := time.UTC
	birthday := time.Date(1993, time.September, 12, 0, 0, 0, 0, location)

	beforeBirthday := time.Date(2026, time.September, 11, 0, 0, 0, 0, location)
	if got := yearsElapsedSince(birthday, beforeBirthday); got != 32 {
		t.Fatalf("years before birthday = %d, want 32", got)
	}

	onBirthday := time.Date(2026, time.September, 12, 0, 0, 0, 0, location)
	if got := yearsElapsedSince(birthday, onBirthday); got != 33 {
		t.Fatalf("years on birthday = %d, want 33", got)
	}
}

func TestDaysUntilNextOccurrence(t *testing.T) {
	location := time.UTC
	eventDate := time.Date(1993, time.September, 12, 0, 0, 0, 0, location)
	today := time.Date(2026, time.September, 10, 0, 0, 0, 0, location)

	if got := daysUntilNextOccurrence(eventDate, today); got != 2 {
		t.Fatalf("daysUntilNextOccurrence() = %d, want 2", got)
	}
}
