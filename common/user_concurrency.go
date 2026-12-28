package common

import (
	"errors"
	"strconv"
	"strings"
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
