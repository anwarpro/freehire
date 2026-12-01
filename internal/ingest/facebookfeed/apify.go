package facebookfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const groupActor = "apify~facebook-groups-scraper"
const apifyURL = "https://api.apify.com/v2"
const maxResponseBytes = 4 << 20

// Apify uses start/poll/dataset requests, never a retry of the paid start request.
// The remote timeout and charge cap still apply if the local worker disconnects.
type Apify struct {
	config  Config
	client  *http.Client
	baseURL string
}

func NewApify(c Config) *Apify {
	return &Apify{config: c, baseURL: apifyURL, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type actorRun struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Dataset       string `json:"defaultDatasetId"`
	StatusMessage string `json:"statusMessage"`
}
type runResponse struct {
	Data actorRun `json:"data"`
}

var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (a *Apify) request(ctx context.Context, method, path string, input any, out any) error {
	var body io.Reader
	if input != nil {
		b, e := json.Marshal(input)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, a.baseURL+path, body)
	if e != nil {
		return fmt.Errorf("Apify request could not be prepared")
	}
	req.Header.Set("Authorization", "Bearer "+a.config.token)
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := a.client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Apify request failed; check connectivity (the start request is not retried)")
	}
	defer res.Body.Close()
	// Do not echo remote bodies: provider errors may contain credentials or inputs.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Apify HTTP %d; check the API token, actor permissions, account credit and run limits", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if e != nil {
		return fmt.Errorf("Apify response could not be read")
	}
	if len(b) > maxResponseBytes {
		return fmt.Errorf("Apify response exceeds the 4 MiB limit")
	}
	if out == nil {
		return nil
	}
	if e = json.Unmarshal(b, out); e != nil {
		return fmt.Errorf("Apify returned an invalid JSON response")
	}
	return nil
}

func (a *Apify) FetchPosts(ctx context.Context, raw string, since time.Time) (result Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	target, e := NormalizeURL(raw)
	if e != nil {
		return result, e
	}
	if a.config.token == "" {
		return result, fmt.Errorf("configure APIFY_TOKEN to collect Facebook posts through Apify")
	}
	input := map[string]any{"startUrls": []map[string]string{{"url": target}}, "resultsLimit": a.config.MaxPosts, "viewOption": "CHRONOLOGICAL", "onlyPostsNewerThan": since.UTC().Format(time.RFC3339)}
	params := url.Values{"timeout": {"120"}, "memory": {"512"}, "maxTotalChargeUsd": {fmt.Sprintf("%.2f", a.config.MaxChargeUSD)}, "restartOnError": {"false"}, "waitForFinish": {"1"}}
	var response runResponse
	if e = a.request(ctx, http.MethodPost, "/acts/"+groupActor+"/runs?"+params.Encode(), input, &response); e != nil {
		return result, e
	}
	run := response.Data
	if !resourceID.MatchString(run.ID) {
		return result, fmt.Errorf("Apify returned an invalid run ID")
	}
	result.RunID = run.ID
	result.Through = time.Now().UTC()
	terminal := false
	defer func() {
		if err != nil {
			err = fmt.Errorf("Apify run %s: %w", run.ID, err)
		}
		if !terminal {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = a.request(cleanup, http.MethodPost, "/actor-runs/"+run.ID+"/abort", nil, nil)
		}
	}()
	for {
		switch run.Status {
		case "SUCCEEDED":
			terminal = true
		case "FAILED", "TIMED-OUT", "ABORTED":
			terminal = true
			return result, fmt.Errorf("Apify run %s ended with status %s", run.ID, run.Status)
		case "READY", "RUNNING", "TIMING-OUT", "ABORTING":
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return result, ctx.Err()
			case <-timer.C:
			}
			if e = a.request(ctx, http.MethodGet, "/actor-runs/"+run.ID+"?waitForFinish=5", nil, &response); e != nil {
				return result, e
			}
			if response.Data.ID != run.ID {
				return result, fmt.Errorf("Apify returned a different run identity")
			}
			run = response.Data
			continue
		default:
			return result, fmt.Errorf("Apify returned an unknown run status")
		}
		break
	}
	if !resourceID.MatchString(run.Dataset) {
		return result, fmt.Errorf("Apify run has no valid dataset")
	}
	var rows []apifyRow
	// Keep status/summary rows too; filtering them out would hide a private group.
	if e = a.request(ctx, http.MethodGet, "/datasets/"+run.Dataset+"/items?format=json&limit="+fmt.Sprint(a.config.MaxPosts+1), nil, &rows); e != nil {
		return result, e
	}
	result.Posts, result.Unreadable, e = parseApifyRows(rows, target)
	if e != nil {
		return result, e
	}
	message := strings.ToLower(run.StatusMessage)
	result.Complete = len(rows) < a.config.MaxPosts && !strings.Contains(message, "charge") && !strings.Contains(message, "budget") && !strings.Contains(message, "limit")
	return result, nil
}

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
type apifyRow struct {
	URL         string            `json:"url"`
	FacebookURL string            `json:"facebookUrl"`
	InputURL    string            `json:"inputUrl"`
	GroupID     string            `json:"facebookId"`
	PostID      string            `json:"legacyId"`
	Time        string            `json:"time"`
	Text        string            `json:"text"`
	Error       json.RawMessage   `json:"error"`
	Attachments []json.RawMessage `json:"attachments"`
}

func parseApifyRows(rows []apifyRow, target string) ([]Post, int, error) {
	posts := []Post{}
	seen := map[string]bool{}
	unreadable := 0
	targetGroup := strings.TrimSuffix(strings.TrimPrefix(target, "https://www.facebook.com/groups/"), "/")
	for _, row := range rows {
		if len(row.Error) > 0 && string(row.Error) != "null" && string(row.Error) != "false" && string(row.Error) != `""` {
			return nil, 0, fmt.Errorf("Facebook group could not be read; inspect privacy and the Apify run")
		}
		owner := row.InputURL
		if owner == "" {
			owner = row.FacebookURL
		}
		normalized, e := NormalizeURL(owner)
		if e != nil || normalized != target {
			return nil, 0, fmt.Errorf("Apify returned an unattributed or different Facebook group")
		}
		group, id, canonical, e := postIdentity(row.URL)
		if e != nil {
			return nil, 0, e
		}
		if group != targetGroup && (row.GroupID == "" || group != row.GroupID) {
			return nil, 0, fmt.Errorf("Apify returned a post from another Facebook group")
		}
		if row.PostID != "" && row.PostID != id {
			return nil, 0, fmt.Errorf("Apify returned inconsistent Facebook post identity")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		text := strings.TrimSpace(row.Text)
		media := json.RawMessage(`[]`)
		if len(row.Attachments) > 0 {
			media, _ = json.Marshal(row.Attachments)
		}
		for _, attachment := range row.Attachments {
			var a struct {
				OCR string `json:"ocrText"`
			}
			if json.Unmarshal(attachment, &a) != nil {
				continue
			}
			ocr := strings.TrimSpace(a.OCR)
			// Facebook accessibility descriptions are not an OCR transcript.
			if ocr != "" && !strings.HasPrefix(strings.ToLower(ocr), "may be ") && !strings.EqualFold(ocr, "no photo description available.") {
				text += "\n\nImage text: " + ocr
			}
		}
		post := Post{ID: id, URL: canonical, Text: strings.TrimSpace(text), Media: media}
		if row.Time != "" {
			v, e := time.Parse(time.RFC3339Nano, row.Time)
			if e != nil {
				return nil, 0, fmt.Errorf("Apify returned an invalid post date")
			}
			post.PostedAt = &v
		}
		if post.Text == "" {
			post.Unreadable = true
			unreadable++
		}
		posts = append(posts, post)
	}
	// An empty dataset is indistinguishable from a login wall in this actor's output.
	if len(rows) == 0 {
		return nil, 0, fmt.Errorf("no verified Facebook posts returned; the group may be empty, private or unavailable")
	}
	return posts, unreadable, nil
}
