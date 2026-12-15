package main

import (
	"testing"

	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
)

func TestGeneralRunExcludesManagedCareerBoardsWithoutMutatingFullRoster(t *testing.T) {
	all := []sources.CompanyEntry{{Provider: "greenhouse", Board: "same", Region: "us", Surface: "company-career"}, {Provider: "greenhouse", Board: "same", Region: "eu", Surface: "curator"}, {Provider: "greenhouse", Board: "other"}}
	ambiguous := pipeline.AmbiguousBoardNames(all)
	kept, excluded := excludeManagedCareerBoards(all)
	if !excluded || len(kept) != 2 || len(all) != 3 || all[0].Surface != "company-career" {
		t.Fatal("incorrect exclusion", kept, excluded)
	}
	if !ambiguous["same"] {
		t.Fatal("managed region was hidden from cross-region sweep safety")
	}
	if kept[0].Region != "eu" || kept[1].Board != "other" {
		t.Fatal("general boards changed")
	}
}
