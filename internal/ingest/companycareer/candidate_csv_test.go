package companycareer

import (
	"strings"
	"testing"
)

func TestCandidateCSVPreservesEvidenceAndGroupsOnlySpelling(t *testing.T) {
	in := CandidateImportInput{Filename: "../Bangladesh.csv", CSV: "\ufeffDistrict,Company Name,Website / Profile,Address\r\nDhaka,ExpressITbd,https://expressitbd.net,\"Dhaka, Bangladesh\"\r\nDhaka,Express IT BD,https://expressitbd.co.uk,Other address\r\nSylhet,Express IT BD Ltd.,https://www.expressitbd.net,\r\n"}
	p, err := parseCandidateCSV(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Filename != "Bangladesh.csv" || p.Rows != 3 || p.Groups != 2 || p.ConflictingDomains != 1 || p.Records[0].Raw["Address"] != "Dhaka, Bangladesh" || p.Records[1].RowNumber != 3 {
		t.Fatalf("lost provenance or incorrect grouping: %+v", p)
	}
	if p.Records[0].Key != p.Records[1].Key || p.Records[0].Key == p.Records[2].Key {
		t.Fatal("candidate keys must preserve legal-form differences")
	}
	withoutBOM := in
	withoutBOM.CSV = strings.TrimPrefix(in.CSV, "\ufeff")
	other, err := parseCandidateCSV(withoutBOM)
	if err != nil || other.Hash == p.Hash {
		t.Fatal("hash must identify exact original UTF-8 bytes including BOM")
	}
}

func TestCandidateCSVSupportsPlacementHeaderOrderAndUntrustedURLs(t *testing.T) {
	in := CandidateImportInput{Filename: "Placed.csv", CSV: "Facebook / LinkedIn URL,Company Website,Company Name\nhttps://www.linkedin.com/company/acme/,https://acme.test,ＡＣＭＥ\njavascript:alert(1),,No site\n,,Blank Site\n"}
	p, err := parseCandidateCSV(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != "placements" || p.Records[0].Key != "acme" || p.URLReview != 1 || p.WithoutURL != 1 || len(p.Records[0].Hosts) != 1 || p.Records[1].URLs[0] != "javascript:alert(1)" {
		t.Fatalf("unexpected parse: %+v", p)
	}
	if host, valid := candidateWebsiteHost("https://facebook.com.evil.test/company"); !valid || host != "facebook.com.evil.test" {
		t.Fatal("host suffix lookalike classified as social")
	}
}

func TestCandidateCSVRejectsEntireMalformedInput(t *testing.T) {
	for _, raw := range []string{
		"Company Name,Company Website,Company Website\nAcme,,\n",
		"Company Name,Company Website,Facebook / LinkedIn URL\nAcme,https://acme.test\n",
		"Company Name,Company Website,Facebook / LinkedIn URL\n!!!,,\n",
		"Company Name,Company Website,Facebook / LinkedIn URL\n",
		"Company Name,Company Website,Facebook / LinkedIn URL\nAcme,\"unclosed,\n",
		"Company Name,Company Website,Facebook / LinkedIn URL\nAcme,\x00,\n",
		strings.Repeat("x", MaxCandidateCSVBytes+1),
	} {
		if _, err := parseCandidateCSV(CandidateImportInput{Filename: "companies.csv", CSV: raw}); err == nil {
			t.Fatal("invalid CSV accepted")
		}
	}
}
