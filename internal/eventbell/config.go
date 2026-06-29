package eventbell

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TableName        string
	KeyName          string
	SortKeyName      string
	EmailFrom        string
	EmailTo          []string
	NotifyDaysBefore []int
	Timezone         *time.Location
}

func LoadConfigFromEnv() (Config, error) {
	timezoneName := getenvDefault("TIMEZONE", "America/New_York")
	location, err := time.LoadLocation(timezoneName)
	if err != nil {
		return Config{}, fmt.Errorf("load TIMEZONE %q: %w", timezoneName, err)
	}

	notifyDaysBefore, err := loadNotifyDaysBefore()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		TableName:        strings.TrimSpace(os.Getenv("TABLE_NAME")),
		KeyName:          getenvDefault("TABLE_KEY_NAME", "name"),
		SortKeyName:      strings.TrimSpace(os.Getenv("TABLE_SORT_KEY_NAME")),
		EmailFrom:        strings.TrimSpace(os.Getenv("EMAIL_FROM")),
		EmailTo:          splitEmails(os.Getenv("EMAIL_TO")),
		NotifyDaysBefore: notifyDaysBefore,
		Timezone:         location,
	}

	if cfg.TableName == "" {
		return Config{}, fmt.Errorf("TABLE_NAME is required")
	}
	if cfg.KeyName == "" {
		return Config{}, fmt.Errorf("TABLE_KEY_NAME cannot be empty")
	}
	if cfg.EmailFrom == "" {
		return Config{}, fmt.Errorf("EMAIL_FROM is required")
	}
	if len(cfg.EmailTo) == 0 {
		return Config{}, fmt.Errorf("EMAIL_TO is required")
	}

	return cfg, nil
}

func loadNotifyDaysBefore() ([]int, error) {
	raw := strings.TrimSpace(os.Getenv("NOTIFY_DAYS_BEFORE"))
	if raw != "" {
		return parseNotifyDaysBefore(raw)
	}

	notifyDaysAhead, err := getenvIntDefault("NOTIFY_DAYS_AHEAD", 7)
	if err != nil {
		return nil, err
	}
	if notifyDaysAhead < 0 {
		return nil, fmt.Errorf("NOTIFY_DAYS_AHEAD must be 0 or greater")
	}

	days := make([]int, 0, notifyDaysAhead+1)
	for day := notifyDaysAhead; day >= 0; day-- {
		days = append(days, day)
	}
	return days, nil
}

func parseNotifyDaysBefore(raw string) ([]int, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t' || r == ' '
	})

	seen := map[int]struct{}{}
	days := make([]int, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}

		day, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("NOTIFY_DAYS_BEFORE must contain only integers: %w", err)
		}
		if day < 0 {
			return nil, fmt.Errorf("NOTIFY_DAYS_BEFORE cannot contain negative values")
		}
		if _, ok := seen[day]; ok {
			continue
		}
		seen[day] = struct{}{}
		days = append(days, day)
	}

	if len(days) == 0 {
		return nil, fmt.Errorf("NOTIFY_DAYS_BEFORE must include at least one day")
	}
	return days, nil
}

func splitEmails(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t' || r == ' '
	})

	emails := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		email := strings.TrimSpace(part)
		if email == "" {
			continue
		}
		key := strings.ToLower(email)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		emails = append(emails, email)
	}
	return emails
}

func getenvDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func getenvIntDefault(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}
