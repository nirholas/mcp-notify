package consistency

import (
	"bufio"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

func majorMinor(t *testing.T, raw, source string) (int, int) {
	t.Helper()
	m := versionPattern.FindStringSubmatch(raw)
	if m == nil {
		t.Fatalf("no Go version found in %q (%s)", raw, source)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major, minor
}

func firstMatchingLine(t *testing.T, path, prefix string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	t.Fatalf("%s has no line starting with %q", path, prefix)
	return ""
}

// The official golang images pin GOTOOLCHAIN=local, so a builder image older
// than the go directive in go.mod cannot build the module at all.
func TestDockerfileBuilderMeetsGoModVersion(t *testing.T) {
	needMajor, needMinor := majorMinor(t, firstMatchingLine(t, "../../go.mod", "go "), "go.mod")
	haveMajor, haveMinor := majorMinor(t, firstMatchingLine(t, "../../Dockerfile", "FROM golang:"), "Dockerfile")

	if haveMajor < needMajor || (haveMajor == needMajor && haveMinor < needMinor) {
		t.Fatalf("Dockerfile builder is Go %d.%d but go.mod requires Go %d.%d", haveMajor, haveMinor, needMajor, needMinor)
	}
}
