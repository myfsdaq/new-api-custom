package common

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func parseUserConcurrencyExemptions(value string) ([]int, error) {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	if len(fields) > 1000 {
		return nil, errors.New("too many exempt UIDs")
	}
	ids := make([]int, 0, len(fields))
	seen := make(map[int]bool, len(fields))
	for _, field := range fields {
		id, err := strconv.Atoi(field)
		if err != nil || id <= 0 {
			return nil, errors.New("exempt UIDs must be positive integers")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

func ValidateUserConcurrencyLimitExemptions(value string) error {
	_, err := parseUserConcurrencyExemptions(value)
	return err
}

// ParseUserIDSet parses comma/whitespace-separated positive integer user IDs into a set.
func ParseUserIDSet(value string) (map[int]bool, error) {
	ids, err := parseUserConcurrencyExemptions(value)
	if err != nil {
		return nil, err
	}
	set := make(map[int]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

func SetUserConcurrencyLimitExemptions(value string) error {
	ids, err := parseUserConcurrencyExemptions(value)
	if err != nil {
		return err
	}
	UserConcurrencyExemptUIDs.Clear()
	for _, id := range ids {
		UserConcurrencyExemptUIDs.Store(id, true)
	}
	return nil
}

func IsUserConcurrencyExempt(userId int) bool {
	_, ok := UserConcurrencyExemptUIDs.Load(userId)
	return ok
}

func SetUserDailyTokenLimitExemptions(value string) error {
	ids, err := parseUserConcurrencyExemptions(value)
	if err != nil {
		return err
	}
	UserDailyTokenExemptUIDs.Clear()
	for _, id := range ids {
		UserDailyTokenExemptUIDs.Store(id, true)
	}
	return nil
}

func IsUserDailyTokenExempt(userId int) bool {
	_, ok := UserDailyTokenExemptUIDs.Load(userId)
	return ok
}

func SetUserModelDailyTokenLimitExemptions(value string) error {
	ids, err := parseUserConcurrencyExemptions(value)
	if err != nil {
		return err
	}
	UserModelDailyTokenExemptUIDs.Clear()
	for _, id := range ids {
		UserModelDailyTokenExemptUIDs.Store(id, true)
	}
	return nil
}

func IsUserModelDailyTokenExempt(userId int) bool {
	_, ok := UserModelDailyTokenExemptUIDs.Load(userId)
	return ok
}

// ParseDailyResetTime parses a local daily reset clock in strict HH:MM format.
// An empty string defaults to midnight (00:00).
func ParseDailyResetTime(value string) (int, int, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, 0, nil
	}
	if len(trimmed) != 5 || trimmed[2] != ':' {
		return 0, 0, errors.New("Reset time must use HH:MM format (00:00 to 23:59)")
	}
	hour, err := strconv.Atoi(trimmed[:2])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, errors.New("Reset time must use HH:MM format (00:00 to 23:59)")
	}
	minute, err := strconv.Atoi(trimmed[3:])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, errors.New("Reset time must use HH:MM format (00:00 to 23:59)")
	}
	return hour, minute, nil
}

func ValidateDailyResetTime(value string) error {
	_, _, err := ParseDailyResetTime(value)
	return err
}

func NormalizeDailyResetTime(value string) (string, error) {
	hour, minute, err := ParseDailyResetTime(value)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%02d:%02d", hour, minute), nil
}

// DailyCycleBounds returns the cycle key and local [start, end) window that
// contains now for a daily reset clock (HH:MM). Midnight keeps the plain
// YYYY-MM-DD key for compatibility with existing Redis keys.
func DailyCycleBounds(now time.Time, resetTime string) (string, time.Time, time.Time) {
	hour, minute, err := ParseDailyResetTime(resetTime)
	if err != nil {
		hour, minute = 0, 0
	}
	loc := now.Location()
	start := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, loc)
	if now.Before(start) {
		start = start.AddDate(0, 0, -1)
	}
	end := start.AddDate(0, 0, 1)
	if hour == 0 && minute == 0 {
		return start.Format("2006-01-02"), start, end
	}
	return fmt.Sprintf("%s@%02d:%02d", start.Format("2006-01-02"), hour, minute), start, end
}
