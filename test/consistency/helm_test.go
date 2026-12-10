package consistency

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const chartDir = "../../deploy/helm/mcp-notify"

// chartCopyWithoutDependencies copies the chart into a temp dir and drops the
// Bitnami subchart dependencies from Chart.yaml. The subcharts can only be
// fetched from the network, and these tests render the chart with the
// bundled PostgreSQL and Redis switched off, so they are not needed.
func chartCopyWithoutDependencies(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "mcp-notify")
	err := filepath.WalkDir(chartDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(chartDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	chartFile := filepath.Join(dst, "Chart.yaml")
	raw, err := os.ReadFile(chartFile)
	if err != nil {
		t.Fatal(err)
	}
	var chart map[string]any
	if err := yaml.Unmarshal(raw, &chart); err != nil {
		t.Fatal(err)
	}
	delete(chart, "dependencies")
	raw, err = yaml.Marshal(chart)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(chartFile, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

type k8sObject struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Data map[string]string `yaml:"data"`
	Spec struct {
		Template struct {
			Spec struct {
				Containers []struct {
					Env []envVar `yaml:"env"`
				} `yaml:"containers"`
			} `yaml:"spec"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

type envVar struct {
	Name      string `yaml:"name"`
	Value     string `yaml:"value"`
	ValueFrom *struct {
		SecretKeyRef *struct {
			Name string `yaml:"name"`
			Key  string `yaml:"key"`
		} `yaml:"secretKeyRef"`
	} `yaml:"valueFrom"`
}

type rendered struct {
	raw     string
	objects []k8sObject
}

func (r rendered) env(t *testing.T, name string) envVar {
	t.Helper()
	for _, o := range r.objects {
		if o.Kind != "Deployment" {
			continue
		}
		for _, c := range o.Spec.Template.Spec.Containers {
			for _, e := range c.Env {
				if e.Name == name {
					return e
				}
			}
		}
	}
	t.Fatalf("the Deployment has no %s environment variable\n%s", name, r.raw)
	return envVar{}
}

// envIndex is the position of an environment variable in the container's
// list. Kubernetes only expands $(NAME) to variables defined earlier.
func (r rendered) envIndex(name string) int {
	for _, o := range r.objects {
		if o.Kind != "Deployment" {
			continue
		}
		for _, c := range o.Spec.Template.Spec.Containers {
			for i, e := range c.Env {
				if e.Name == name {
					return i
				}
			}
		}
	}
	return -1
}

func helmTemplate(t *testing.T, chart string, args ...string) (rendered, error) {
	t.Helper()
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm is not installed")
	}
	cmdArgs := append([]string{"template", "rel", chart,
		"--set", "postgresql.enabled=false",
		"--set", "redis.enabled=false"}, args...)
	cmd := exec.Command(helm, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return rendered{}, errors.New(strings.TrimSpace(stderr.String()))
	}
	r := rendered{raw: stdout.String()}
	dec := yaml.NewDecoder(&stdout)
	for {
		var o k8sObject
		if err := dec.Decode(&o); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("helm template produced invalid YAML: %v\n%s", err, r.raw)
		}
		r.objects = append(r.objects, o)
	}
	return r, nil
}

func mustTemplate(t *testing.T, chart string, args ...string) rendered {
	t.Helper()
	r, err := helmTemplate(t, chart, args...)
	if err != nil {
		t.Fatalf("helm template failed: %v", err)
	}
	return r
}

func requireSecretRef(t *testing.T, e envVar, secret, key string) {
	t.Helper()
	if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil {
		t.Fatalf("%s must come from a secret, got value %q", e.Name, e.Value)
	}
	ref := e.ValueFrom.SecretKeyRef
	if ref.Name != secret || ref.Key != key {
		t.Fatalf("%s reads secret %s key %s, want %s key %s", e.Name, ref.Name, ref.Key, secret, key)
	}
}

// The password of an external database must reach the daemon, and it must do
// so through a secret, never through the ConfigMap.
func TestChartExternalDatabasePasswordComesFromTheSecret(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "externalDatabase.host=db.example.internal",
		"--set", "externalDatabase.port=6432",
		"--set", "externalDatabase.username=notify",
		"--set", "externalDatabase.database=registry",
		"--set", "externalDatabase.existingSecret=db-credentials",
		"--set", "externalDatabase.existingSecretKey=pg-pass",
		"--set", "externalRedis.host=cache.example.internal",
	)

	password := r.env(t, "DATABASE_PASSWORD")
	requireSecretRef(t, password, "db-credentials", "pg-pass")

	url := r.env(t, "DATABASE_URL")
	if url.ValueFrom != nil {
		t.Fatalf("DATABASE_URL should be assembled from the pieces, got a reference")
	}
	want := "postgres://notify:$(DATABASE_PASSWORD)@db.example.internal:6432/registry"
	if url.Value != want {
		t.Fatalf("DATABASE_URL = %q, want %q", url.Value, want)
	}
	if r.envIndex("DATABASE_PASSWORD") > r.envIndex("DATABASE_URL") {
		t.Fatal("DATABASE_PASSWORD must be listed before DATABASE_URL or Kubernetes will not expand it")
	}
}

func TestChartExternalDatabaseSSLMode(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "externalDatabase.host=db.example.internal",
		"--set", "externalDatabase.existingSecret=db-credentials",
		"--set", "externalDatabase.sslmode=verify-full",
	)
	want := "postgres://mcpwatch:$(DATABASE_PASSWORD)@db.example.internal:5432/mcpwatch?sslmode=verify-full"
	if got := r.env(t, "DATABASE_URL").Value; got != want {
		t.Fatalf("DATABASE_URL = %q, want %q", got, want)
	}
}

// A database that needs no password still gets a correct URL.
func TestChartExternalDatabaseWithoutPassword(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart, "--set", "externalDatabase.host=db.example.internal")
	want := "postgres://mcpwatch@db.example.internal:5432/mcpwatch"
	if got := r.env(t, "DATABASE_URL").Value; got != want {
		t.Fatalf("DATABASE_URL = %q, want %q", got, want)
	}
}

func TestChartExternalRedisPasswordComesFromTheSecret(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "externalDatabase.host=db.example.internal",
		"--set", "externalRedis.host=cache.example.internal",
		"--set", "externalRedis.existingSecret=redis-credentials",
	)
	requireSecretRef(t, r.env(t, "REDIS_PASSWORD"), "redis-credentials", "redis-password")
	want := "redis://:$(REDIS_PASSWORD)@cache.example.internal:6379/0"
	if got := r.env(t, "REDIS_URL").Value; got != want {
		t.Fatalf("REDIS_URL = %q, want %q", got, want)
	}
	if r.envIndex("REDIS_PASSWORD") > r.envIndex("REDIS_URL") {
		t.Fatal("REDIS_PASSWORD must be listed before REDIS_URL")
	}
}

// With the whole URL held in a secret the chart passes it through untouched.
func TestChartTopLevelExistingSecretStillWins(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart, "--set", "existingSecret=all-urls")
	requireSecretRef(t, r.env(t, "DATABASE_URL"), "all-urls", "database-url")
	requireSecretRef(t, r.env(t, "REDIS_URL"), "all-urls", "redis-url")
}

// No database configured is a mistake the chart should name, not render as
// an empty DATABASE_URL that the daemon then rejects at boot.
func TestChartWithoutADatabaseFailsToRender(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	_, err := helmTemplate(t, chart)
	if err == nil {
		t.Fatal("rendering with no database configured should fail")
	}
	for _, want := range []string{"externalDatabase.host", "postgresql.enabled", "existingSecret"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q should mention %s", err, want)
		}
	}
}

// No password value may appear in any ConfigMap, whichever way the chart is
// configured.
func TestChartNeverRendersPasswordsIntoAConfigMap(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "externalDatabase.host=db.example.internal",
		"--set", "externalDatabase.existingSecret=db-credentials",
		"--set", "externalRedis.host=cache.example.internal",
		"--set", "externalRedis.existingSecret=redis-credentials",
	)
	pw := regexp.MustCompile(`(?i)password|postgres://|redis://`)
	for _, o := range r.objects {
		if o.Kind != "ConfigMap" {
			continue
		}
		for k, v := range o.Data {
			if pw.MatchString(k) || pw.MatchString(v) {
				t.Fatalf("ConfigMap %s carries %s=%s", o.Metadata.Name, k, v)
			}
		}
	}
}

// The bundled PostgreSQL subchart names its service and its secret after the
// release, not after this chart, and generates the password when none is
// set, so the URL has to read it from the subchart's secret.
func TestChartBundledDatabaseReadsThePasswordFromTheSubchartSecret(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "postgresql.enabled=true",
		"--set", "redis.enabled=true",
	)
	requireSecretRef(t, r.env(t, "DATABASE_PASSWORD"), "rel-postgresql", "password")
	want := "postgres://mcpwatch:$(DATABASE_PASSWORD)@rel-postgresql:5432/mcpwatch?sslmode=disable"
	if got := r.env(t, "DATABASE_URL").Value; got != want {
		t.Fatalf("DATABASE_URL = %q, want %q", got, want)
	}
	if got, want := r.env(t, "REDIS_URL").Value, "redis://rel-redis-master:6379/0"; got != want {
		t.Fatalf("REDIS_URL = %q, want %q", got, want)
	}
}

func TestChartBundledDatabaseHonoursItsOwnSecretAndName(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "postgresql.enabled=true",
		"--set", "postgresql.fullnameOverride=pg",
		"--set", "postgresql.auth.existingSecret=pg-secret",
		"--set", "postgresql.auth.secretKeys.userPasswordKey=user-pw",
	)
	requireSecretRef(t, r.env(t, "DATABASE_PASSWORD"), "pg-secret", "user-pw")
	if got := r.env(t, "DATABASE_URL").Value; !strings.Contains(got, "@pg:5432/") {
		t.Fatalf("DATABASE_URL = %q, want host pg", got)
	}
}

func TestChartRefusesAPlainRedisPassword(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	_, err := helmTemplate(t, chart,
		"--set", "externalDatabase.host=db.example.internal",
		"--set", "externalRedis.host=cache.example.internal",
		"--set", "externalRedis.password=hunter2",
	)
	if err == nil || !strings.Contains(err.Error(), "externalRedis.existingSecret") {
		t.Fatalf("a plain Redis password should be refused with a pointer to existingSecret, got %v", err)
	}
}

func TestChartBundledRedisWithAuthReadsTheSubchartSecret(t *testing.T) {
	chart := chartCopyWithoutDependencies(t)
	r := mustTemplate(t, chart,
		"--set", "postgresql.enabled=true",
		"--set", "redis.enabled=true",
		"--set", "redis.auth.enabled=true",
	)
	requireSecretRef(t, r.env(t, "REDIS_PASSWORD"), "rel-redis", "redis-password")
	if got, want := r.env(t, "REDIS_URL").Value, "redis://:$(REDIS_PASSWORD)@rel-redis-master:6379/0"; got != want {
		t.Fatalf("REDIS_URL = %q, want %q", got, want)
	}
}
