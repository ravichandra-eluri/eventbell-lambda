package eventbell

import "time"

const eventDateLayout = "2006-01-02"

func yearsElapsedSince(startDate, today time.Time) int {
	years := today.Year() - startDate.Year()
	if anniversaryDate(startDate, today.Year()).After(dateOnly(today)) {
		years--
	}
	if years < 0 {
		return 0
	}
	return years
}

func daysUntilNextOccurrence(eventDate, today time.Time) int {
	today = dateOnly(today)
	next := anniversaryDate(eventDate, today.Year())
	if next.Before(today) {
		next = anniversaryDate(eventDate, today.Year()+1)
	}
	return int(next.Sub(today).Hours() / 24)
}

func anniversaryDate(original time.Time, year int) time.Time {
	month := original.Month()
	day := original.Day()
	if month == time.February && day == 29 && !isLeapYear(year) {
		day = 28
	}
	return time.Date(year, month, day, 0, 0, 0, 0, original.Location())
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}
