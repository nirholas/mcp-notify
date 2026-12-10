package api

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	specs "github.com/nirholas/mcp-notify/api"
)

var pathParam = regexp.MustCompile(`\{[^}]*\}`)

type openAPIDoc struct {
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas    map[string]any `yaml:"schemas"`
		Responses  map[string]any `yaml:"responses"`
		Parameters map[string]any `yaml:"parameters"`
	} `yaml:"components"`
}

// specOperations returns "METHOD /normalised/path" for every documented
// operation. The document's servers URL is /api/v1, except for the two
// root-level health routes, which declare their own server.
func specOperations(t *testing.T, doc openAPIDoc) map[string]bool {
	t.Helper()
	ops := map[string]bool{}
	for path, item := range doc.Paths {
		full := "/api/v1" + path
		if path == "/health" || path == "/ready" {
			full = path
		}
		for method := range item {
			switch method {
			case "get", "post", "put", "patch", "delete":
				ops[strings.ToUpper(method)+" "+pathParam.ReplaceAllString(full, "{}")] = true
			}
		}
	}
	return ops
}

// undocumentedRoutes are served on purpose but are not part of the API
// contract: the interactive docs page and the spec file itself.
var undocumentedRoutes = map[string]bool{
	"GET /api/docs":         true,
	"GET /api/openapi.yaml": true,
}

func routerOperations(t *testing.T, r chi.Router) map[string]bool {
	t.Helper()
	ops := map[string]bool{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/")
		if route == "" {
			route = "/"
		}
		ops[method+" "+pathParam.ReplaceAllString(route, "{}")] = true
		return nil
	})
	require.NoError(t, err)
	return ops
}

func loadSpec(t *testing.T) (openAPIDoc, string) {
	t.Helper()
	var doc openAPIDoc
	require.NoError(t, yaml.Unmarshal(specs.OpenAPISpec, &doc))
	return doc, string(specs.OpenAPISpec)
}

// The spec and the router must describe the same set of operations, so a route
// added to one without the other fails here.
func TestOpenAPIDocumentsExactlyTheRoutesTheRouterServes(t *testing.T) {
	doc, _ := loadSpec(t)
	f := newRouterFixture(t, true)

	served := routerOperations(t, f.srv.Router())
	for op := range undocumentedRoutes {
		delete(served, op)
	}
	documented := specOperations(t, doc)

	var missing, extra []string
	for op := range served {
		if !documented[op] {
			missing = append(missing, op)
		}
	}
	for op := range documented {
		if !served[op] {
			extra = append(extra, op)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	assert.Empty(t, missing, "routes served but missing from api/openapi.yaml")
	assert.Empty(t, extra, "operations in api/openapi.yaml that the router does not serve")
}

// Every route behind an API-key middleware must declare a security
// requirement, and no public route may.
func TestOpenAPISecurityMatchesTheAuthMiddleware(t *testing.T) {
	doc, _ := loadSpec(t)

	for path, item := range doc.Paths {
		for method, raw := range item {
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				continue
			}
			op, _ := raw.(map[string]any)
			security, _ := op["security"].([]any)
			keyed := strings.HasPrefix(path, "/subscriptions/{id}") || (path == "/subscriptions" && method == "get")
			if keyed {
				assert.NotEmpty(t, security, "%s %s must declare security", method, path)
			} else {
				assert.Empty(t, security, "%s %s is public and must not declare security", method, path)
			}
		}
	}
}

// Every $ref must point at something defined in components.
func TestOpenAPIRefsResolve(t *testing.T) {
	doc, raw := loadSpec(t)
	refs := regexp.MustCompile(`\$ref: '#/components/(\w+)/(\w+)'`).FindAllStringSubmatch(raw, -1)
	require.NotEmpty(t, refs)

	for _, m := range refs {
		var defined map[string]any
		switch m[1] {
		case "schemas":
			defined = doc.Components.Schemas
		case "responses":
			defined = doc.Components.Responses
		case "parameters":
			defined = doc.Components.Parameters
		default:
			t.Fatalf("unexpected component section %q", m[1])
		}
		assert.Contains(t, defined, m[2], "unresolved $ref %s/%s", m[1], m[2])
	}
}
