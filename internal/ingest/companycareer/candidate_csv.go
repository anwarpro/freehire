package companycareer

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const MaxCandidateCSVBytes = 2 * 1024 * 1024

type CandidateImportInput struct {
	Filename string `json:"filename"`
	CSV      string `json:"csv"`
}

type CandidateInputRow struct {
	Key       string            `json:"key"`
	Name      string            `json:"name"`
	RowNumber int               `json:"row_number"`
	District  string            `json:"district"`
	Raw       map[string]string `json:"raw"`
	URLs      []string          `json:"urls"`
	Hosts     []string          `json:"hosts"`
}

type CandidateImportPreview struct {
	Filename           string `json:"filename"`
	Hash               string `json:"hash"`
	Format             string `json:"format"`
	Rows               int    `json:"rows"`
	Groups             int    `json:"groups"`
	ExistingGroups     int64  `json:"existing_groups"`
	NewGroups          int64  `json:"new_groups"`
	WithoutURL         int    `json:"without_url"`
	URLReview          int    `json:"url_review"`
	ConflictingDomains int    `json:"conflicting_domains"`
	AlreadyImported    bool   `json:"already_imported"`
	ImportID           int64  `json:"import_id"`
}

type parsedCandidateImport struct {
	CandidateImportPreview
	Records []CandidateInputRow
	Keys    []string
}

// Candidate keys group spelling variants for review; legal forms stay intact.
// They are not catalogue company slugs and do not assert employer identity.
func candidateNameKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, cases.Fold().String(norm.NFKC.String(name)))
}

func candidateWebsiteHost(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsFunc(raw, unicode.IsControl) {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com") || host == "facebook.com" || strings.HasSuffix(host, ".facebook.com") || host == "fb.com" || host == "fb.me" {
		return "", true
	}
	return host, true
}

func parseCandidateCSV(in CandidateImportInput) (parsedCandidateImport, error) {
	out := parsedCandidateImport{}
	if len(in.CSV) > MaxCandidateCSVBytes || !utf8.ValidString(in.CSV) || strings.ContainsRune(in.CSV, '\x00') {
		return out, fmt.Errorf("CSV must be UTF-8 text, without NUL bytes, up to 2 MB")
	}
	filename := filepath.Base(strings.ReplaceAll(in.Filename, "\\", "/"))
	if filename == "." || len(filename) > 255 || !strings.HasSuffix(strings.ToLower(filename), ".csv") || strings.ContainsFunc(filename, unicode.IsControl) {
		return out, fmt.Errorf("choose a CSV filename up to 255 bytes")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(in.CSV, "\ufeff")))
	header, err := r.Read()
	if err != nil {
		return out, fmt.Errorf("CSV header could not be read")
	}
	bd := []string{"District", "Company Name", "Website / Profile", "Address"}
	placed := []string{"Company Name", "Company Website", "Facebook / LinkedIn URL"}
	sorted := slices.Clone(header)
	slices.Sort(sorted)
	format := ""
	for name, columns := range map[string][]string{"bangladesh": bd, "placements": placed} {
		slices.Sort(columns)
		if slices.Equal(sorted, columns) {
			format = name
		}
	}
	if format == "" {
		return out, fmt.Errorf("expected the Bangladesh or placement-list CSV headers, with no extra or duplicate columns")
	}
	sum := sha256.Sum256([]byte(in.CSV))
	out.CandidateImportPreview = CandidateImportPreview{Filename: filename, Hash: hex.EncodeToString(sum[:]), Format: format}
	domains := map[string]map[string]bool{}
	for number := 2; ; number++ {
		fields, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, fmt.Errorf("CSV record %d is malformed: check quoting and column count", number)
		}
		if len(out.Records) >= 10000 {
			return out, fmt.Errorf("CSV exceeds 10,000 data rows")
		}
		raw := map[string]string{}
		for i, h := range header {
			if len(fields[i]) > 4096 {
				return out, fmt.Errorf("CSV record %d has a field longer than 4,096 bytes", number)
			}
			raw[h] = fields[i]
		}
		name := strings.TrimSpace(raw["Company Name"])
		key := candidateNameKey(name)
		if key == "" || utf8.RuneCountInString(name) > 200 || strings.ContainsFunc(name, unicode.IsControl) {
			return out, fmt.Errorf("CSV record %d needs a company name with 1–200 characters", number)
		}
		row := CandidateInputRow{Key: key, Name: name, RowNumber: number, District: raw["District"], Raw: raw, URLs: []string{}, Hosts: []string{}}
		if domains[key] == nil {
			domains[key] = map[string]bool{}
			out.Keys = append(out.Keys, key)
		}
		for _, column := range []string{"Website / Profile", "Company Website", "Facebook / LinkedIn URL"} {
			value := strings.TrimSpace(raw[column])
			if value == "" {
				continue
			}
			row.URLs = append(row.URLs, value)
			host, valid := candidateWebsiteHost(value)
			if !valid {
				out.URLReview++
			} else if host != "" {
				row.Hosts = append(row.Hosts, host)
				domains[key][host] = true
			}
		}
		if len(row.URLs) == 0 {
			out.WithoutURL++
		}
		out.Records = append(out.Records, row)
	}
	if len(out.Records) == 0 {
		return out, fmt.Errorf("CSV contains no company rows")
	}
	for _, hosts := range domains {
		if len(hosts) > 1 {
			out.ConflictingDomains++
		}
	}
	out.Rows, out.Groups = len(out.Records), len(out.Keys)
	return out, nil
}
