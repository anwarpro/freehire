// Command linkedin-feed-probe tests bounded Apify access without writing jobs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
)

type result struct {
	URL   string              `json:"url"`
	Posts []linkedinfeed.Post `json:"posts,omitempty"`
	Error string              `json:"error,omitempty"`
}

func main() { os.Exit(run()) }
func run() int {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: linkedin-feed-probe <LinkedIn company/group URLs...>")
		return 1
	}
	cfg, err := linkedinfeed.LoadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if cfg.Provider != "apify" || !cfg.Configured {
		fmt.Fprintln(os.Stderr, "configure APIFY_TOKEN and LINKEDIN_FEED_PROVIDER=apify")
		return 1
	}
	if len(os.Args) > 4 {
		fmt.Fprintln(os.Stderr, "a probe accepts at most three sources")
		return 1
	}
	// The pilot deliberately samples at most three posts from each source.
	if cfg.MaxPosts > 3 {
		cfg.MaxPosts = 3
	}
	targets := []string{}
	seen := map[string]bool{}
	for _, raw := range os.Args[1:] {
		target, e := linkedinfeed.NormalizeURL(raw)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		if !seen[target] {
			targets = append(targets, target)
			seen[target] = true
		}
	}
	client := linkedinfeed.NewApify(cfg)
	results := []result{}
	failed := false
	for _, target := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
		posts, e := client.FetchPosts(ctx, target)
		cancel()
		r := result{URL: target, Posts: posts}
		if e != nil {
			r.Error = e.Error()
			failed = true
		}
		results = append(results, r)
	}
	if err = json.NewEncoder(os.Stdout).Encode(results); err != nil {
		return 1
	}
	if failed {
		return 1
	}
	return 0
}
