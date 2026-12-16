package launcher

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mozilla-platform-ops/relops-launcher/internal/catalog"
	"github.com/mozilla-platform-ops/relops-launcher/internal/selfupdate"
)

func TestCatalogOnlyUpdate(t *testing.T) {
	private, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(private.PublicKey().Bytes())
	bundled, err := catalog.Bundled()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	executable := filepath.Join(root, "relops")
	original := []byte("installed launcher")
	if err := os.WriteFile(executable, original, 0755); err != nil {
		t.Fatal(err)
	}

	const revision = "2099-01-01.10"
	makeCatalog := func(schema int, revision string) ([]byte, []byte) {
		data := []byte(fmt.Sprintf(`{"schema_version":%d,"revision":%q,"tools":[{"id":"new-tool","name":"New tool","description":"A new tool","default":{"kind":"web","url":"https://example.org/"}}]}`, schema, revision))
		signature, err := private.Sign(nil, data, nil)
		if err != nil {
			t.Fatal(err)
		}
		return data, []byte(base64.StdEncoding.EncodeToString(signature) + "\n")
	}
	data, signature := makeCatalog(1, revision)
	older := "2099-01-01.9"
	releases := []byte(fmt.Sprintf(`[{"tag_name":%q,"prerelease":true},{"tag_name":%q,"prerelease":true},{"tag_name":"catalog-2099-01-02.1","prerelease":true,"draft":true},{"tag_name":"catalog-2099-01-03.1"}]`, catalogTagPrefix+older, catalogTagPrefix+revision))
	var out bytes.Buffer
	stableStatus := http.StatusOK
	listStatus := http.StatusOK
	listRequests := 0
	assetRequests := 0
	config := selfupdate.Config{
		Current: "1.0.0", Executable: executable, Out: &out,
		Client: &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
			status := http.StatusOK
			var body []byte
			switch r.URL.Path {
			case "/repos/" + selfupdate.Repository + "/releases/latest":
				body, status = []byte(`{"tag_name":"v1.0.0"}`), stableStatus
			case "/repos/" + selfupdate.Repository + "/releases":
				listRequests++
				body, status = releases, listStatus
			case "/" + selfupdate.Repository + "/releases/download/catalog-" + revision + "/catalog.json":
				assetRequests++
				body = data
			case "/" + selfupdate.Repository + "/releases/download/catalog-" + revision + "/catalog.json.sig":
				assetRequests++
				body = signature
			default:
				t.Fatalf("unexpected update request %s", r.URL)
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}, nil
		})},
	}
	ctx := context.Background()

	config.Check = true
	if err := runUpdates(ctx, config, cache, key); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Catalog "+revision+" available") || !strings.Contains(out.String(), "relops 1.0.0 is up to date") {
		t.Fatalf("check output: %s", &out)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("check wrote a cache: %v", err)
	}

	config.Check = false
	out.Reset()
	stableStatus = http.StatusServiceUnavailable
	if err := runUpdates(ctx, config, cache, key); err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("stable channel error: %v", err)
	}
	if !strings.Contains(out.String(), "Updated catalog to "+revision) {
		t.Fatalf("catalog did not update independently: %s", &out)
	}
	active, source, err := selectCatalog(bundled, cache, key)
	if err != nil || active.Revision != revision || source != "Cached catalog " {
		t.Fatalf("active catalog: %s %s %v", source, active.Revision, err)
	}
	if _, err := active.Lookup("new-tool"); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(executable)
	if err != nil || !bytes.Equal(installed, original) {
		t.Fatalf("launcher changed: %q, %v", installed, err)
	}

	assetRequests = 0
	if err := updateCatalog(ctx, config, cache, key); err != nil || assetRequests != 0 {
		t.Fatalf("downloaded same or older revision: requests=%d error=%v", assetRequests, err)
	}

	// An invalid cached signature falls back to the bundled catalog offline.
	if err := writeCachedCatalog(cache, signedCatalog{Data: data, Signature: []byte("invalid")}); err != nil {
		t.Fatal(err)
	}
	active, _, err = selectCatalog(bundled, cache, key)
	if err != nil || active.Revision != bundled.Revision {
		t.Fatalf("bundled fallback: %s, %v", active.Revision, err)
	}

	// Serve a newer tag and keep an older, usable catalog in the cache.
	previous, previousSignature := makeCatalog(1, older)
	if err := writeCachedCatalog(cache, signedCatalog{Data: previous, Signature: previousSignature}); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(cache, catalogCacheName)
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, want string
		schema     int
		revision   string
		tamper     bool
	}{
		{"signature", "signature is invalid", 1, revision, true},
		{"schema", "may require a newer launcher", 2, revision, false},
		{"tag mismatch", "does not match release tag", 1, older, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, signature = makeCatalog(tc.schema, tc.revision)
			if tc.tamper {
				data = append(data, ' ')
			}
			err := updateCatalog(ctx, config, cache, key)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			after, err := os.ReadFile(cachePath)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("catalog cache changed: %s %v", after, err)
			}
		})
	}

	t.Run("daily refresh", func(t *testing.T) {
		autoCache := filepath.Join(root, "automatic")
		job := backgroundUpdate{
			marker: filepath.Join(autoCache, catalogRefreshMarker),
			run:    func(ctx context.Context) error { return updateCatalog(ctx, config, autoCache, key) },
		}
		data, signature = makeCatalog(1, revision)
		listRequests = 0
		if err := job.runIfDue(ctx); err != nil {
			t.Fatal(err)
		}
		active, _, err := selectCatalog(bundled, autoCache, key)
		if err != nil || active.Revision != revision {
			t.Fatalf("background refresh installed %q: %v", active.Revision, err)
		}
		if err := job.runIfDue(ctx); err != nil || listRequests != 1 {
			t.Fatalf("same-day requests=%d, error=%v", listRequests, err)
		}

		yesterday := time.Now().Add(-backgroundUpdateInterval - time.Minute)
		if err := os.Chtimes(job.marker, yesterday, yesterday); err != nil {
			t.Fatal(err)
		}
		listStatus = http.StatusServiceUnavailable
		if err := job.runIfDue(ctx); err == nil {
			t.Fatal("expected the simulated network failure")
		}
		if err := job.runIfDue(ctx); err != nil || listRequests != 2 {
			t.Fatalf("requests after failure=%d, error=%v", listRequests, err)
		}
		active, _, err = selectCatalog(bundled, autoCache, key)
		if err != nil || active.Revision != revision {
			t.Fatalf("background failure changed the active catalog to %q: %v", active.Revision, err)
		}
		listStatus = http.StatusOK
		if err := updateCatalog(ctx, config, autoCache, key); err != nil || listRequests != 3 {
			t.Fatalf("explicit update requests=%d, error=%v", listRequests, err)
		}
	})
}

func TestCatalogReleaseSearchPaginates(t *testing.T) {
	tags := make([]map[string]any, 100)
	for i := range tags {
		tags[i] = map[string]any{"tag_name": "v1.0.0"}
	}
	client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
		var body []byte
		switch r.URL.Query().Get("page") {
		case "1":
			var err error
			body, err = json.Marshal(tags)
			if err != nil {
				t.Fatal(err)
			}
		case "2":
			body = []byte(`[{"tag_name":"catalog-2099-01-01.1","prerelease":true}]`)
		default:
			t.Fatalf("unexpected search request: %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	got, err := latestCatalogRevision(context.Background(), selfupdate.Config{Client: client}, "2098-01-01.1")
	if err != nil || got != "2099-01-01.1" {
		t.Fatalf("latest catalog revision = %q, %v", got, err)
	}
}
