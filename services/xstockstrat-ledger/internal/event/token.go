package event

import (
	"errors"
	"strconv"
)

const (
	DefaultPageSize = 100
	MaxPageSize     = 1000
	ReplayBatchSize = 1000
	ExportBatchSize = 1000
)

var ErrInvalidPageToken = errors.New("invalid page_token")

func PageLimit(requested int32) int {
	if requested <= 0 {
		return DefaultPageSize
	}
	return min(int(requested), MaxPageSize)
}

func ParsePageToken(token string) (seq int64, first bool, err error) {
	if token == "" {
		return 0, true, nil
	}
	for i := 0; i < len(token); i++ {
		if token[i] < '0' || token[i] > '9' {
			return 0, false, ErrInvalidPageToken
		}
	}
	if len(token) > 19 {
		return 0, false, ErrInvalidPageToken
	}
	seq, err = strconv.ParseInt(token, 10, 64)
	if err != nil {
		return 0, false, ErrInvalidPageToken
	}
	return seq, false, nil
}
