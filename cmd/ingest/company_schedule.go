package main

import "github.com/strelov1/freehire/internal/ingest/sources"

// General runs must not bypass managed source cadence. Keep the original roster
// for cross-region ambiguity checks and force any narrowed run to board-only sweep.
func excludeManagedCareerBoards(all []sources.CompanyEntry) ([]sources.CompanyEntry, bool) {
	kept := make([]sources.CompanyEntry, 0, len(all))
	excluded := false
	for _, entry := range all {
		if entry.Surface == "company-career" {
			excluded = true
			continue
		}
		kept = append(kept, entry)
	}
	return kept, excluded
}
