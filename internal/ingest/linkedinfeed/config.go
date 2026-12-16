package linkedinfeed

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
	c := Config{Settings: Settings{Provider: strings.TrimSpace(os.Getenv("LINKEDIN_FEED_PROVIDER")), MaxPosts: 10, MaxChargeUSD: 0.10, IntervalHours: 24}, token: strings.TrimSpace(os.Getenv("APIFY_TOKEN"))}
	if c.Provider == "" {
		c.Provider = "apify"
	}
	if c.Provider != "apify" && c.Provider != "direct" {
		return c, fmt.Errorf("LINKEDIN_FEED_PROVIDER must be apify or direct")
	}
	if raw := os.Getenv("LINKEDIN_APIFY_MAX_POSTS"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 1 || v > 20 {
			return c, fmt.Errorf("LINKEDIN_APIFY_MAX_POSTS must be 1–20")
		}
		c.MaxPosts = v
	}
	if raw := os.Getenv("LINKEDIN_APIFY_MAX_CHARGE_USD"); raw != "" {
		v, e := strconv.ParseFloat(raw, 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0.01 || v > 1 {
			return c, fmt.Errorf("LINKEDIN_APIFY_MAX_CHARGE_USD must be 0.01–1.00")
		}
		c.MaxChargeUSD = v
	}
	if raw := os.Getenv("LINKEDIN_FEED_INTERVAL_HOURS"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 6 || v > 168 {
			return c, fmt.Errorf("LINKEDIN_FEED_INTERVAL_HOURS must be 6–168")
		}
		c.IntervalHours = v
	}
	c.Configured = c.Provider == "direct" || c.token != ""
	if !c.Configured {
		c.Message = "Configure APIFY_TOKEN in the server and tools environment to enable Apify collection."
	}
	return c, nil
}

func (c Config) Due(lastAttempt time.Time, now time.Time) bool {
	return lastAttempt.IsZero() || !lastAttempt.Add(time.Duration(c.IntervalHours)*time.Hour).After(now)
}
