package app

import "testing"

func TestAlignPlanToCatalogMatchesRenamedClaudeSKUs(t *testing.T) {
	catalog := []string{
		"claude/cc-enterprise",
		"claude/cc-max",
		"claude/cc-pro",
		"claude/cc-team-premium",
		"claude/cc-team-standard",
		"claude/cc-ultra",
	}
	cases := map[string]string{
		"claude/cc-team-premium":  "claude/cc-team-premium",
		"claude/cc-Team Premium":  "claude/cc-team-premium",
		"claude/cc-team premium":  "claude/cc-team-premium",
		"claude/cc-Team Standard": "claude/cc-team-standard",
		"claude/cc-Pro":           "claude/cc-pro",
		"claude/cc-max-5x":        "claude/cc-max",
		"claude/cc-max-20x":       "claude/cc-ultra",
		"agy/pro":                 "agy/pro",
	}
	for in, want := range cases {
		if got := alignPlanToCatalog(in, catalog); got != want {
			t.Fatalf("align %q = %q, want %q", in, got, want)
		}
	}
}

func TestAlignPlanToCatalogKeepsLegacyCatalogSpelling(t *testing.T) {
	catalog := []string{"claude/cc-max-20x", "claude/cc-max-5x", "claude/cc-Pro", "claude/cc-Team Premium"}
	if got := alignPlanToCatalog("claude/cc-pro", catalog); got != "claude/cc-Pro" {
		t.Fatalf("legacy pro align = %q", got)
	}
	if got := alignPlanToCatalog("claude/cc-team-premium", catalog); got != "claude/cc-Team Premium" {
		t.Fatalf("legacy team align = %q", got)
	}
	if got := alignPlanToCatalog("claude/cc-max-5x", catalog); got != "claude/cc-max-5x" {
		t.Fatalf("legacy max should stay when catalog still has it, got %q", got)
	}
}
