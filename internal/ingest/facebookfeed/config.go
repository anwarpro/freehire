package facebookfeed

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Settings is safe to return to an admin. Credentials never enter this shape.
type Settings struct {
	Provider      string  `json:"provider"`
	Configured    bool    `json:"configured"`
	Message       string  `json:"message"`
	MaxPosts      int     `json:"max_posts"`
	MaxChargeUSD  float64 `json:"max_charge_usd"`
	IntervalHours int     `json:"interval_hours"`
}

type Config struct {
	Settings
	token string
}

func LoadConfig() (Config, error) {
	c := Config{Settings: Settings{Provider: "apify", MaxPosts: 50, MaxChargeUSD: 0.50, IntervalHours: 6}, token: strings.TrimSpace(os.Getenv("APIFY_TOKEN"))}
	if raw := os.Getenv("FACEBOOK_APIFY_MAX_POSTS"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 1 || v > 500 {
			return c, fmt.Errorf("FACEBOOK_APIFY_MAX_POSTS must be 1–500")
		}
		c.MaxPosts = v
	}
	if raw := os.Getenv("FACEBOOK_APIFY_MAX_CHARGE_USD"); raw != "" {
		v, e := strconv.ParseFloat(raw, 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0.01 || v > 5 {
			return c, fmt.Errorf("FACEBOOK_APIFY_MAX_CHARGE_USD must be 0.01–5.00")
		}
		c.MaxChargeUSD = v
	}
	if raw := os.Getenv("FACEBOOK_GROUP_INTERVAL_HOURS"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 6 || v > 168 {
			return c, fmt.Errorf("FACEBOOK_GROUP_INTERVAL_HOURS must be 6–168")
		}
		c.IntervalHours = v
	}
	c.Configured = c.token != ""
	if !c.Configured {
		c.Message = "Configure APIFY_TOKEN in the server and tools environment to enable Apify collection."
	}
	return c, nil
}

func (c Config) Due(lastAttempt time.Time, now time.Time) bool {
	return lastAttempt.IsZero() || !lastAttempt.Add(time.Duration(c.IntervalHours)*time.Hour).After(now)
}

// Since overlaps recent successful coverage to catch delayed feed delivery and edits.
// Missing coverage starts with a bounded seven-day pilot window.
func Since(through, now time.Time) time.Time {
	if through.IsZero() {
		return now.Add(-7 * 24 * time.Hour)
	}
	return through.Add(-2 * time.Hour)
}
