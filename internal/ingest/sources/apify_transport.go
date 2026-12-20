package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/strelov1/freehire/internal/platform/htmltext"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const apifyMaxResponseBytes = 4 << 20

// ApifyTransport shares bounded start/poll/abort semantics between paid collectors.
// Paid starts are never retried, and remote errors never enter logs verbatim.
type ApifyTransport struct {
	client  *http.Client
	baseURL string
	token   string
}

func NewApifyTransport(client *http.Client, baseURL, token string) *ApifyTransport {
	return &ApifyTransport{client: client, baseURL: baseURL, token: token}
}

type ApifyRun struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Dataset string `json:"defaultDatasetId"`
	Store   string `json:"defaultKeyValueStoreId"`
}
type apifyRunResponse struct {
	Data ApifyRun `json:"data"`
}

var apifyResourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (a *ApifyTransport) Request(ctx context.Context, method, path string, input any, out any) error {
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
	req.Header.Set("Authorization", "Bearer "+a.token)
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
	b, e := io.ReadAll(io.LimitReader(res.Body, apifyMaxResponseBytes+1))
	if e != nil {
		return fmt.Errorf("Apify response could not be read")
	}
	if len(b) > apifyMaxResponseBytes {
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

func (a *ApifyTransport) Run(ctx context.Context, actor string, input any, charge float64, timeout, memory, maxItems int) (result ApifyRun, err error) {
	params := url.Values{"timeout": {strconv.Itoa(timeout)}, "memory": {strconv.Itoa(memory)}, "maxTotalChargeUsd": {fmt.Sprintf("%.2f", charge)}, "restartOnError": {"false"}, "waitForFinish": {"1"}, "maxItems": {strconv.Itoa(maxItems)}}
	var response apifyRunResponse
	if e := a.Request(ctx, http.MethodPost, "/acts/"+actor+"/runs?"+params.Encode(), input, &response); e != nil {
		return ApifyRun{}, e
	}
	run := response.Data
	if !apifyResourceID.MatchString(run.ID) {
		return ApifyRun{}, fmt.Errorf("Apify returned an invalid run ID")
	}
	terminal := false
	defer func() {
		if err != nil {
			err = fmt.Errorf("Apify run %s: %w", run.ID, err)
		}
		if !terminal {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = a.Request(cleanup, http.MethodPost, "/actor-runs/"+run.ID+"/abort", nil, nil)
		}
	}()
	for {
		switch run.Status {
		case "SUCCEEDED":
			terminal = true
		case "FAILED", "TIMED-OUT", "ABORTED":
			terminal = true
			return ApifyRun{}, fmt.Errorf("Apify run %s ended with status %s", run.ID, run.Status)
		case "READY", "RUNNING", "TIMING-OUT", "ABORTING":
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ApifyRun{}, ctx.Err()
			case <-timer.C:
			}
			if e := a.Request(ctx, http.MethodGet, "/actor-runs/"+run.ID+"?waitForFinish=5", nil, &response); e != nil {
				return ApifyRun{}, e
			}
			if response.Data.ID != run.ID {
				return ApifyRun{}, fmt.Errorf("Apify returned a different run identity")
			}
			run = response.Data
			continue
		default:
			return ApifyRun{}, fmt.Errorf("Apify returned an unknown run status")
		}
		break
	}
	if !apifyResourceID.MatchString(run.Dataset) {
		return ApifyRun{}, fmt.Errorf("Apify run has no valid dataset")
	}
	return run, nil
}

// newJobApifyTransport shares the same no-redirect, bounded HTTP policy as LinkedIn.
func newJobApifyTransport() *ApifyTransport {
	return NewApifyTransport(&http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://api.apify.com/v2", strings.TrimSpace(os.Getenv("APIFY_TOKEN")))
}

func (a *ApifyTransport) jobRows(ctx context.Context, actor string, input any, out any) error {
	return a.jobRowsLimited(ctx, actor, input, out, 20)
}

func (a *ApifyTransport) jobRowsLimited(ctx context.Context, actor string, input any, out any, limit int) error {
	if limit < 1 || limit > 40 {
		return fmt.Errorf("invalid paid job item bound")
	}
	if a.token == "" {
		return fmt.Errorf("configure APIFY_TOKEN before collecting paid jobs")
	}
	run, err := a.Run(ctx, actor, input, 0.10, 180, 2048, limit)
	if err != nil {
		return err
	}
	return a.Request(ctx, http.MethodGet, fmt.Sprintf("/datasets/%s/items?format=json&limit=%d", run.Dataset, limit+1), nil, out)
}

// Search settings are explicit and bounded; invalid configuration fails before a paid start.
func jobSearchSetting(name, fallback string) (string, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	if len(raw) > 200 || strings.ContainsAny(raw, "\r\n\x00") {
		return "", fmt.Errorf("%s must be one search value of at most 200 bytes", name)
	}
	return raw, nil
}

func apifyJobBody(markup, plain string) string {
	if strings.TrimSpace(markup) == "" {
		markup = "<p>" + strings.ReplaceAll(html.EscapeString(plain), "\n", "<br>") + "</p>"
	}
	body := sanitizeHTML(markup)
	if strings.TrimSpace(htmltext.ToText(body)) == "" {
		return ""
	}
	return body
}
func apifyApplicationURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" {
		return ""
	}
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), "utm_") {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
func apifyJobHost(raw, domain string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && (strings.EqualFold(u.Hostname(), domain) || strings.HasSuffix(strings.ToLower(u.Hostname()), "."+domain))
}
