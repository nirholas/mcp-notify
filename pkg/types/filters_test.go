package types

import "testing"

func TestMatchNamespace(t *testing.T) {
	cases := []struct {
		name, pattern string
		want          bool
	}{
		{"io.github.acme/notes", "io.github.acme", true},
		{"io.github.acme", "io.github.acme", true},
		{"io.github.acme/notes", "io.github.acme/notes", true},
		{"io.github.acme/notes", "io.github.ac", false},
		{"io.github.acme2/notes", "io.github.acme", false},
		{"io.github.acme/notes", "io.github.*", true},
		{"com.example/x", "io.github.*", false},
		{"io.github.acme/notes-mcp", "*-mcp", true},
		{"io.github.acme/notes", "*-mcp", false},
		{"anything/at-all", "*", true},
	}
	for _, c := range cases {
		if got := MatchNamespace(c.name, c.pattern); got != c.want {
			t.Errorf("MatchNamespace(%q, %q) = %v, want %v", c.name, c.pattern, got, c.want)
		}
	}
}

func TestKeywords(t *testing.T) {
	kws := SplitKeywords(" DeFi, ,swap ")
	if len(kws) != 2 || kws[0] != "defi" || kws[1] != "swap" {
		t.Fatalf("SplitKeywords = %q", kws)
	}
	if !MatchKeywords("io.x/a", "Token SWAP", kws) {
		t.Error("expected a case-insensitive description match")
	}
	if MatchKeywords("io.x/a", "notes", kws) {
		t.Error("expected no match")
	}
	if !MatchKeywords("io.x/a", "", nil) {
		t.Error("no keywords matches everything")
	}
}
