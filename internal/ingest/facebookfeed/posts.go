package facebookfeed

import (
	"encoding/json"
	"time"
)

type Post struct {
	ID         string
	URL        string
	Text       string
	PostedAt   *time.Time
	Media      json.RawMessage
	Unreadable bool
}
type Result struct {
	Posts      []Post
	RunID      string
	Through    time.Time
	Complete   bool
	Unreadable int
}
