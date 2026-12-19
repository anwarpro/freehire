package config

import "testing"

func TestCurriculumModelConfiguration(t *testing.T) {
	t.Setenv("CURRICULUM_MODEL", "example-extractor")
	cfg := Load()
	if cfg.CurriculumModel != "example-extractor" {
		t.Fatalf("curriculum model=%q", cfg.CurriculumModel)
	}
}
