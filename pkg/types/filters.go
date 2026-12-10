package types

import "strings"

// MatchNamespace reports whether a server belongs to a namespace pattern.
//
// A pattern containing "*" is a glob over the whole server name, where "*"
// matches any run of characters and may appear at either end ("io.github.*",
// "*-mcp"). A plain pattern is a namespace: it matches every server published
// under it ("io.github.acme" matches "io.github.acme/notes") and the one server
// whose full name equals it. A namespace is never matched as a bare prefix, so
// "io.github.ac" does not match "io.github.acme/notes".
func MatchNamespace(serverName, pattern string) bool {
	if !strings.Contains(pattern, "*") {
		return serverName == pattern || strings.HasPrefix(serverName, pattern+"/")
	}
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(serverName, strings.TrimSuffix(pattern, "*"))
	}
	if strings.HasPrefix(pattern, "*") {
		return strings.HasSuffix(serverName, strings.TrimPrefix(pattern, "*"))
	}
	return serverName == pattern
}

// SplitKeywords turns a comma separated list into trimmed lower-case terms,
// dropping empty entries.
func SplitKeywords(raw string) []string {
	var out []string
	for _, kw := range strings.Split(raw, ",") {
		if kw = strings.ToLower(strings.TrimSpace(kw)); kw != "" {
			out = append(out, kw)
		}
	}
	return out
}

// MatchKeywords reports whether any keyword appears, ignoring case, in the
// server name or description. An empty keyword list matches everything.
func MatchKeywords(serverName, description string, keywords []string) bool {
	if len(keywords) == 0 {
		return true
	}
	text := strings.ToLower(serverName + " " + description)
	for _, kw := range keywords {
		if strings.Contains(text, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}
