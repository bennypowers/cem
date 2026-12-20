/*
Copyright © 2026 Benny Powers

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <http://www.gnu.org/licenses/>.
*/
package routes

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bennypowers.dev/cem/health"
	"bennypowers.dev/cem/internal/platform"
	M "bennypowers.dev/cem/manifest"
	"bennypowers.dev/cem/serve/middleware"
	"github.com/stretchr/testify/assert"
)

// Inline: pure function, scalar assertions

func TestFilterHealthByComponent(t *testing.T) {
	result := &health.HealthResult{
		Modules: []health.ModuleReport{
			{
				Path: "src/button.js",
				Declarations: []health.ComponentReport{
					{TagName: "my-button", Name: "MyButton", Score: 80, MaxScore: 100},
					{TagName: "my-icon", Name: "MyIcon", Score: 60, MaxScore: 100},
				},
			},
		},
		Recommendations: []string{
			"my-button: add description (+5 pts)",
			"my-icon: add summary (+3 pts)",
		},
	}

	t.Run("filters by tag name", func(t *testing.T) {
		filtered := filterHealthByComponent(result, "my-button")
		assert.Len(t, filtered.Modules, 1)
		assert.Len(t, filtered.Modules[0].Declarations, 1)
		assert.Equal(t, "my-button", filtered.Modules[0].Declarations[0].TagName)
		assert.Equal(t, 80, filtered.OverallScore)
		assert.Equal(t, 100, filtered.OverallMax)
	})

	t.Run("filters recommendations", func(t *testing.T) {
		filtered := filterHealthByComponent(result, "my-button")
		assert.Len(t, filtered.Recommendations, 1)
		assert.Contains(t, filtered.Recommendations[0], "my-button")
	})

	t.Run("no match returns empty", func(t *testing.T) {
		filtered := filterHealthByComponent(result, "nonexistent")
		assert.Empty(t, filtered.Modules)
	})
}

func TestMarkdown(t *testing.T) {
	t.Run("converts markdown to HTML", func(t *testing.T) {
		result := markdown("**bold** text")
		assert.Contains(t, string(result), "<strong>bold</strong>")
	})

	t.Run("empty string", func(t *testing.T) {
		result := markdown("")
		assert.Empty(t, string(result))
	})
}

func TestPackageHasDemo(t *testing.T) {
	pkg := PackageNavigation{
		Name: "my-pkg",
		Elements: []ElementListing{
			{TagName: "my-button", Demos: []DemoListing{{URL: "/demo/button/"}}},
			{TagName: "my-card", Demos: []DemoListing{{URL: "/demo/card/"}}},
		},
	}

	assert.True(t, packageHasDemo(pkg, "/demo/button/"))
	assert.True(t, packageHasDemo(pkg, "/demo/card/"))
	assert.False(t, packageHasDemo(pkg, "/demo/icon/"))
}

func TestElementHasDemo(t *testing.T) {
	el := ElementListing{
		TagName: "my-button",
		Demos:   []DemoListing{{URL: "/demo/button/"}},
	}

	assert.True(t, elementHasDemo(el, "/demo/button/"))
	assert.False(t, elementHasDemo(el, "/demo/card/"))
}

func TestBuildPackageListingsFromRoutes(t *testing.T) {
	routes := map[string]*DemoRouteEntry{
		"/demo/button/": {
			TagName:     "my-button",
			PackageName: "@my/elements",
			Demo:        &M.Demo{URL: "/demo/button/", Description: "Button demo"},
			Declaration: &M.CustomElementDeclaration{},
		},
		"/demo/card/": {
			TagName:     "my-card",
			PackageName: "@my/elements",
			Demo:        &M.Demo{URL: "/demo/card/", Description: "Card demo"},
			Declaration: &M.CustomElementDeclaration{},
		},
	}

	pkgs, err := buildPackageListingsFromRoutes(routes)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)
	assert.Equal(t, "@my/elements", pkgs[0].Name)
	assert.Len(t, pkgs[0].Elements, 2)
}

// Inline assertions: pure function, scalar fields checked individually
func TestExtractElementListings_ExternalDemoMarkedExternal(t *testing.T) {
	manifestJSON := `{
		"schemaVersion": "1.0.0",
		"modules": [
			{
				"kind": "javascript-module",
				"path": "src/my-element.js",
				"declarations": [
					{
						"kind": "class",
						"name": "MyElement",
						"tagName": "my-element",
						"customElement": true,
						"demos": [
							{
								"url": "https://example.com/demo/",
								"description": "External demo"
							},
							{
								"url": "./demo/index.html",
								"description": "Local demo"
							}
						]
					}
				]
			}
		]
	}`

	var pkg M.Package
	err := json.Unmarshal([]byte(manifestJSON), &pkg)
	assert.NoError(t, err)

	listings, err := extractElementListings(&pkg, "test-pkg", "")
	assert.NoError(t, err)
	assert.Len(t, listings, 1)
	assert.Len(t, listings[0].Demos, 2)

	var externalDemo, localDemo *DemoListing
	for i := range listings[0].Demos {
		d := &listings[0].Demos[i]
		if d.External {
			externalDemo = d
		} else {
			localDemo = d
		}
	}

	assert.NotNil(t, externalDemo, "external demo should have External=true")
	assert.Equal(t, "https://example.com/demo/", externalDemo.URL)
	assert.NotNil(t, localDemo, "local demo should have External=false")
}

func TestResolveViaRoutingTable(t *testing.T) {
	demoRoutes := map[string]*middleware.DemoRouteEntry{
		"/elements/button/demo/": {
			FilePath:    "elements/button/demo/index.html",
			PackageName: "my-pkg",
		},
	}
	ctx := &mockContext{watchDir: "/project", demoRoutes: demoRoutes}
	cfg := Config{Context: ctx}

	t.Run("matches prefix", func(t *testing.T) {
		result := resolveViaRoutingTable("/elements/button/button.css", cfg)
		assert.Contains(t, result, "button.css")
	})

	t.Run("no match", func(t *testing.T) {
		result := resolveViaRoutingTable("/elements/card/card.css", cfg)
		assert.Empty(t, result)
	})

	t.Run("nil routes", func(t *testing.T) {
		nilCtx := &mockContext{watchDir: "/project"}
		result := resolveViaRoutingTable("/anything", Config{Context: nilCtx})
		assert.Empty(t, result)
	})
}

func TestResolveViaDemoSubresource_EdgeCases(t *testing.T) {
	demoRoutes := map[string]*middleware.DemoRouteEntry{
		"/elements/avatar/demo/sizes/": {
			FilePath:    "elements/avatar/demo/sizes.html",
			PackageName: "my-pkg",
		},
	}
	ctx := &mockContext{watchDir: "/project", demoRoutes: demoRoutes}
	cfg := Config{Context: ctx}

	t.Run("resolves subresource", func(t *testing.T) {
		result := resolveViaDemoSubresource("/elements/avatar/demo/sizes/image.jpg", cfg)
		assert.Contains(t, result, "image.jpg")
	})

	t.Run("no match", func(t *testing.T) {
		result := resolveViaDemoSubresource("/unrelated/path", cfg)
		assert.Empty(t, result)
	})

	t.Run("path traversal rejected", func(t *testing.T) {
		result := resolveViaDemoSubresource("/elements/avatar/demo/sizes/../../../etc/passwd", cfg)
		assert.Empty(t, result)
	})

	t.Run("nil routes", func(t *testing.T) {
		nilCtx := &mockContext{watchDir: "/project"}
		result := resolveViaDemoSubresource("/anything", Config{Context: nilCtx})
		assert.Empty(t, result)
	})
}

func TestStripDemoURLPrefix(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		path   string
		want   string
	}{
		{"empty prefix", "", "/elements/x/demo/", "/elements/x/demo/"},
		{"prefix stripped", "/elements", "/elements/my-element/demo/basic.html", "/my-element/demo/basic.html"},
		{"unprefixed path passes through", "/elements", "/my-element/demo/basic.html", "/my-element/demo/basic.html"},
		{"path equals prefix maps to root", "/elements", "/elements", "/"},
		{"partial-segment prefix not stripped", "/elem", "/elements/my-element/demo/", "/elements/my-element/demo/"},
		{"substring of segment not stripped", "/elements", "/elements-footer/logo.css", "/elements-footer/logo.css"},
		{"prefix with nested segments", "/a/b", "/a/b/c/d.css", "/c/d.css"},
		{"prefix longer than path", "/elements/demo", "/elements", "/elements"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &mockContext{demoURLPrefix: tt.prefix}
			got := stripDemoURLPrefix(tt.path, Config{Context: ctx})
			assert.Equal(t, tt.want, got)
		})
	}
}

// fakePathResolver resolves each request path to a fixed source path.
type fakePathResolver struct {
	mapping map[string]string
}

func (f fakePathResolver) ResolveTsSource(string) string { return "" }

func (f fakePathResolver) ResolveSourcePath(requestPath, _, _ string) string {
	return f.mapping[requestPath]
}

// Inline: exercises the candidate-loop fallback in servePackageStaticAsset,
// which needs a writable MapFS and a scripted resolver rather than a golden.
func TestServePackageStaticAsset_FallsBackWhenLiteralCandidateMissing(t *testing.T) {
	fs := platform.NewMapFS(map[string]string{
		// Keys include the watch dir prefix because MapFS resolves
		// absolute paths by stripping only the leading slash.
		"project/elements/my-element/demo/basic.css": "/* exists */",
	})
	ctx := &mockContext{
		watchDir:      "/project",
		demoURLPrefix: "/elements",
		fs:            fs,
		pathResolver: fakePathResolver{mapping: map[string]string{
			// Literal candidate resolves to a file that does not exist,
			// so the stripped alias must be tried before giving up.
			"/elements/my-element/demo/basic.css": "/missing/my-element/demo/basic.css",
			"/my-element/demo/basic.css":          "/elements/my-element/demo/basic.css",
		}},
	}
	cfg := Config{Context: ctx}

	// Red test: current code stops at the literal candidate when it resolves,
	// even though the file cannot be read, so the request is not handled.
	w := httptest.NewRecorder()
	assert.True(t, servePackageStaticAsset(w, httptest.NewRequest(http.MethodGet, "/elements/my-element/demo/basic.css", nil), cfg))
	assert.Equal(t, "/* exists */", w.Body.String())
}

// partialReadFS wraps a FileSystem, returning partial content alongside an
// error for a designated path, mimicking os.ReadFile's behavior when a read
// fails partway through.
type partialReadFS struct {
	platform.FileSystem
	failPath string
}

func (p partialReadFS) ReadFile(name string) ([]byte, error) {
	if name == p.failPath {
		return []byte("partial"), errors.New("read failed midway")
	}
	return p.FileSystem.ReadFile(name)
}

// Inline: error-injecting wrapper per the project testing convention; MapFS
// cannot produce partial-content-with-error reads.
func TestServePackageStaticAsset_PartialReadOnFinalCandidate(t *testing.T) {
	fs := partialReadFS{FileSystem: platform.NewMapFS(nil), failPath: "/project/missing.css"}
	ctx := &mockContext{
		watchDir:      "/project",
		demoURLPrefix: "/elements",
		fs:            fs,
		pathResolver: fakePathResolver{mapping: map[string]string{
			"/elements/missing.css": "/missing.css",
			"/missing.css":          "/missing.css",
		}},
	}
	cfg := Config{Context: ctx}

	// Red test: a failed final read must not be served, even though
	// ReadFile returned non-nil partial content.
	w := httptest.NewRecorder()
	assert.False(t, servePackageStaticAsset(w, httptest.NewRequest(http.MethodGet, "/elements/missing.css", nil), cfg))
}

// Inline: exercises the workspace-mode branch of serveDemoRoute with a
// prefixed request, which needs a workspace context and nav rendering rather
// than a golden.
func TestServeDemoRoute_WorkspacePrefixedRequest(t *testing.T) {
	manifest := `{"schemaVersion":"1.0.0","modules":[{"kind":"javascript-module","path":"src/alpha-element.ts","declarations":[{"kind":"class","customElement":true,"name":"AlphaElement","tagName":"alpha-element","demos":[{"description":"Basic Demo","url":"/elements/alpha-element/demo/basic.html"}]}]}]}`
	fs := platform.NewMapFS(map[string]string{
		"project/packages/alpha/demo/basic.html": `<alpha-element>Workspace Demo</alpha-element>`,
	})
	entry := &middleware.DemoRouteEntry{
		LocalRoute:  "/alpha-element/demo/basic.html",
		TagName:     "alpha-element",
		FilePath:    "demo/basic.html",
		PackageName: "alpha",
		PackagePath: "/project/packages/alpha",
		Demo:        &M.Demo{Description: "Basic Demo", URL: "/elements/alpha-element/demo/basic.html"},
	}
	ctx := &mockContext{
		watchDir:          "/project",
		isWorkspace:       true,
		demoURLPrefix:     "/elements",
		fs:                fs,
		demoRoutes:        map[string]*middleware.DemoRouteEntry{"/alpha-element/demo/basic.html": entry},
		manifestBytes:     []byte(manifest),
		workspacePackages: []middleware.WorkspacePackage{{Name: "alpha", Path: "/project/packages/alpha", Manifest: []byte(manifest)}},
	}
	cfg := Config{Context: ctx, Templates: NewTemplateRegistry(nil)}

	w := httptest.NewRecorder()
	assert.True(t, serveDemoRoute(w, httptest.NewRequest(http.MethodGet, "/elements/alpha-element/demo/basic.html", nil), cfg))
	assert.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "<cem-serve")
	assert.Contains(t, body, "Workspace Demo")
	assert.Contains(t, body, `aria-expanded="true"`)
}
