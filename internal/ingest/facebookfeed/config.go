package facebookfeed

// Settings is safe to return to an admin. Credentials never enter this shape.
type Settings struct {
	Provider      string  `json:"provider"`
	Configured    bool    `json:"configured"`
	Message       string  `json:"message"`
	MaxPosts      int     `json:"max_posts"`
	MaxChargeUSD  float64 `json:"max_charge_usd"`
	IntervalHours int     `json:"interval_hours"`
}

type Config struct{ Settings }

// Facebook content is delivered by Museboard; this service never scrapes it.
// Keep the existing safe metadata shape without reading outbound credentials.
func LoadConfig() (Config, error) {
	return Config{Settings: Settings{Provider: "external", Configured: false, Message: "Facebook API scraping is disabled. Museboard pushes posts through external intake."}}, nil
}
