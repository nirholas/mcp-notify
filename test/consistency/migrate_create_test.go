package consistency

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gooseTemplate is what "goose create ... sql" writes, so a file made by
// make migrate-create has the same shape as one made by the goose command.
const gooseTemplate = `-- +goose Up
-- +goose StatementBegin
SELECT 'up SQL query';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 'down SQL query';
-- +goose StatementEnd
`

var migrationName = regexp.MustCompile(`^(\d+)_[a-z0-9_]+\.sql$`)

func makeMigrationsDir(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("-- +goose Up\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func makeCreate(t *testing.T, dir, name string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	cmd := exec.Command("make", "--no-print-directory", "migrate-create", "MIGRATIONS_DIR="+dir, "name="+name)
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestMigrateCreateContinuesTheNumberingOfTheExistingFiles(t *testing.T) {
	dir := makeMigrationsDir(t, "001_first.sql", "002_second.sql", "004_fourth.sql")
	if out, err := makeCreate(t, dir, "add_probe"); err != nil {
		t.Fatalf("make migrate-create failed: %v\n%s", err, out)
	}
	want := []string{"001_first.sql", "002_second.sql", "004_fourth.sql", "005_add_probe.sql"}
	got := filesIn(t, dir)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("files after create = %v, want %v", got, want)
	}
	body, err := os.ReadFile(filepath.Join(dir, "005_add_probe.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != gooseTemplate {
		t.Fatalf("new file is not the goose template:\n%s", body)
	}
}

func TestMigrateCreateKeepsTheWidthOfTheExistingNumbers(t *testing.T) {
	dir := makeMigrationsDir(t, "00001_first.sql", "00002_second.sql")
	if out, err := makeCreate(t, dir, "add_probe"); err != nil {
		t.Fatalf("make migrate-create failed: %v\n%s", err, out)
	}
	if got := filesIn(t, dir); got[len(got)-1] != "00003_add_probe.sql" {
		t.Fatalf("files after create = %v, want the last to be 00003_add_probe.sql", got)
	}
}

func TestMigrateCreateStartsAtOneInAnEmptyDirectory(t *testing.T) {
	dir := makeMigrationsDir(t)
	if out, err := makeCreate(t, dir, "first"); err != nil {
		t.Fatalf("make migrate-create failed: %v\n%s", err, out)
	}
	if got := filesIn(t, dir); len(got) != 1 || got[0] != "001_first.sql" {
		t.Fatalf("files after create = %v, want [001_first.sql]", got)
	}
}

func TestMigrateCreateRejectsNamesThatAreNotSnakeCase(t *testing.T) {
	for _, name := range []string{"Add Probe", "../escape", "add-probe", "with.dot"} {
		dir := makeMigrationsDir(t, "001_first.sql")
		out, err := makeCreate(t, dir, name)
		if err == nil {
			t.Errorf("name %q was accepted: %s", name, out)
		}
		if got := filesIn(t, dir); len(got) != 1 {
			t.Errorf("name %q left files behind: %v", name, got)
		}
	}
}

func TestMigrateCreateNamesFollowTheExistingMigrations(t *testing.T) {
	// The real directory: every file has the same width and a unique number,
	// so the next file made by the target has an unambiguous name.
	entries, err := os.ReadDir("../../internal/db/migrations")
	if err != nil {
		t.Fatal(err)
	}
	width, seen := 0, map[string]string{}
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("%s does not match NNN_snake_case.sql", e.Name())
			continue
		}
		if width == 0 {
			width = len(m[1])
		}
		if len(m[1]) != width {
			t.Errorf("%s has a %d digit number, the others have %d", e.Name(), len(m[1]), width)
		}
		if prev, dup := seen[m[1]]; dup {
			t.Errorf("%s and %s share the number %s", prev, e.Name(), m[1])
		}
		seen[m[1]] = e.Name()
	}
}
