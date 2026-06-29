package eventbell

import (
	"reflect"
	"testing"
)

func TestSplitEmails(t *testing.T) {
	got := splitEmails("a@example.com, b@example.com;A@example.com\nc@example.com")
	want := []string{"a@example.com", "b@example.com", "c@example.com"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitEmails() = %#v, want %#v", got, want)
	}
}

func TestParseNotifyDaysBefore(t *testing.T) {
	got, err := parseNotifyDaysBefore("7, 2, 1, 0, 7")
	if err != nil {
		t.Fatalf("parseNotifyDaysBefore() error = %v", err)
	}

	want := []int{7, 2, 1, 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseNotifyDaysBefore() = %#v, want %#v", got, want)
	}
}
