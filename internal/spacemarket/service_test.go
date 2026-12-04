package spacemarket

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-bot/internal/accountsettings"
	"go-bot/internal/spaces"
	"go-bot/plugin"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = f.Write([]byte(content))
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func stores(t *testing.T, root string) (*spaces.Store, *accountsettings.Store) {
	t.Helper()
	s, err := spaces.Open(filepath.Join(root, ".dsh", "spaces", "spaces.sqlite"), filepath.Join(root, "workspaces", "spaces"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a, err := accountsettings.Create(filepath.Join(root, ".dsh", "account.json"), accountsettings.New("alice", plugin.Settings{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, a
}
func settled(t *testing.T, s *Service, id string) View {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v := s.View()
		if _, ok := v.Installations[id]; ok {
			return v
		}
		if v.Operations[id].State == "failed" {
			return v
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("installation did not settle")
	return View{}
}
func TestInstallCreatesOrdinarySpaceAndPersistsOrigin(t *testing.T) {
	root := t.TempDir()
	store, account := stores(t, root)
	archive := zipBytes(t, map[string]string{"project/package.json": `{"scripts":{"build":"node build.mjs"}}`, "project/src/main.js": "source", "app/index.html": `<h1>Trip</h1><script src="./assets/app.js"></script>`, "app/assets/app.js": "window.bundled=true"})
	var downloads, catalogCalls atomic.Int32
	var server *httptest.Server
	entry := Entry{ID: "trip", Name: Text{"en": "Trip", "zh-CN": "旅行"}, Summary: Text{"en": "Your itinerary"}, Icon: "map", PackageID: "trip-source-commit", Size: int64(len(archive)), Screenshots: []string{"cover.png"}}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			catalogCalls.Add(1)
			w.Header().Set("ETag", `"one"`)
			_ = json.NewEncoder(w).Encode([]Entry{entry})
		case "/trip.zip":
			downloads.Add(1)
			_, _ = w.Write(archive)
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("cover"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	entry.PackageURL = server.URL + "/trip.zip"
	entry.SourceURL = server.URL + "/source"
	entry.AssetBase = server.URL + "/"
	s := New(t.Context(), store, account, server.URL+"/catalog.json")
	defer s.Close()
	if err := s.Remote.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := s.Install("trip", "zh-CN"); err != nil {
			t.Fatal(err)
		}
	}
	v := settled(t, s, "trip")
	installed, ok := v.Installations["trip"]
	if !ok {
		t.Fatal(v)
	}
	space, err := store.Get(t.Context(), installed.SpaceID)
	if err != nil || !space.Published || space.Title != "旅行" || space.ID == "trip" {
		t.Fatal(space, err)
	}
	for _, p := range []string{"package.json", "src/main.js"} {
		if _, e := os.Stat(filepath.Join(space.ProjectPath, p)); e != nil {
			t.Fatal(e)
		}
	}
	for _, p := range []string{"project", "app", "dist"} {
		if _, e := os.Stat(filepath.Join(space.ProjectPath, p)); !os.IsNotExist(e) {
			t.Fatal("transport/build folder leaked", p, e)
		}
	}
	if _, e := os.Stat(filepath.Join(root, ".dsh", "spaces", "apps", space.ID, "current", "files", "assets", "app.js")); e != nil {
		t.Fatal(e)
	}
	d, err := store.ReadData(t.Context(), space.ID)
	if err != nil || string(d.Value) != "{}" {
		t.Fatal(d, err)
	}
	assets, err := store.Assets(t.Context(), space.ID, 0)
	if err != nil || len(assets.Assets) != 0 {
		t.Fatal("package files became uploads", assets, err)
	}
	if _, err := store.WriteData(t.Context(), space.ID, spaces.Data{Value: json.RawMessage(`{"private":true}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Install("trip", "en"); err != nil {
		t.Fatal(err)
	}
	if downloads.Load() != 1 || catalogCalls.Load() != 1 {
		t.Fatal(downloads.Load(), catalogCalls.Load())
	}
	d, _ = store.ReadData(t.Context(), space.ID)
	if string(d.Value) != `{"private":true}` {
		t.Fatal("repeat install replaced user data")
	}
	reopened, err := accountsettings.Open(filepath.Join(root, ".dsh", "account.json"), "alice", nil)
	if err != nil || reopened.Snapshot().Spaces["trip"] != installed {
		t.Fatal("origin not durable", err)
	}
	if installed.CatalogURL != s.Remote.URL || installed.PackageID != entry.PackageID || installed.InstalledAt == "" {
		t.Fatal(installed)
	}
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, httptest.NewRequest("GET", Path+"/trip/assets/cover.png", nil))
	if response.Code != 200 || response.Body.String() != "cover" {
		t.Fatal(response.Code, response.Body)
	}
	// A second account receives an independent local instance and empty data.
	otherStore, otherAccount := stores(t, t.TempDir())
	other := New(t.Context(), otherStore, otherAccount, s.Remote.URL)
	defer other.Close()
	if err := other.Remote.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := other.Install("trip", "en"); err != nil {
		t.Fatal(err)
	}
	otherView := settled(t, other, "trip")
	otherID := otherView.Installations["trip"].SpaceID
	if otherID == space.ID || otherID == "" {
		t.Fatal(otherView)
	}
	otherData, err := otherStore.ReadData(t.Context(), otherID)
	if err != nil || string(otherData.Value) != "{}" {
		t.Fatal(otherData, err)
	}
}

func TestBadPackagesAndRetryLeaveNoPartialSpace(t *testing.T) {
	for _, bad := range []map[string]string{
		{"project/src.js": "source", "app/no-index.html": "bad"},
		{"project/../../escape": "bad", "app/index.html": "bad"},
		{"project/src.js": "source", "app/index.html": "ok", "private/data.json": "bad"},
	} {
		t.Run(fmt.Sprint(len(bad), bad["app/no-index.html"]), func(t *testing.T) {
			store, account := stores(t, t.TempDir())
			archive := zipBytes(t, bad)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive) }))
			defer server.Close()
			s := New(t.Context(), store, account, server.URL)
			defer s.Close()
			s.Remote.entries = []Entry{{ID: "trip", Name: Text{"en": "Trip"}, PackageURL: server.URL, PackageID: "bad", Size: int64(len(archive))}}
			for range 2 {
				if err := s.Install("trip", "en"); err != nil {
					t.Fatal(err)
				}
				v := settled(t, s, "trip")
				if v.Operations["trip"].State != "failed" || len(v.Installations) != 0 {
					t.Fatal(v)
				}
				rows, err := store.List(t.Context())
				if err != nil || len(rows) != 0 {
					t.Fatal("partial Space visible", rows, err)
				}
			}
		})
	}
}

func TestCatalogRefreshIsIndependentAndPreservesLastGoodSnapshot(t *testing.T) {
	var calls atomic.Int32
	var failed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if failed.Load() {
			http.Error(w, "offline", 503)
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	m := NewRemote(server.URL)
	if _, err := m.Entries(); err == nil {
		t.Fatal("initial failure looks empty")
	}
	if err := m.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	failed.Store(true)
	if err := m.Refresh(t.Context()); err == nil {
		t.Fatal("expected failure")
	}
	for range 5 {
		entries, err := m.Entries()
		if err != nil || len(entries) != 0 {
			t.Fatal(entries, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("read fetched upstream", calls.Load())
	}
}

func TestHTTPOnlyInstallsCatalogIDsAndJobsOutliveRequests(t *testing.T) {
	store, account := stores(t, t.TempDir())
	s := New(t.Context(), store, account, "http://127.0.0.1/catalog")
	defer s.Close()
	s.Remote.entries = []Entry{}
	for _, input := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", Path + "/unknown/install", `{"language":"en"}`, 404},
		{"POST", Path + "/unknown/install", `{"url":"https://example.com/arbitrary.zip"}`, 400},
		{"DELETE", Path + "/trip/install", `{}`, 405},
		{"POST", Path + "/trip/update", `{}`, 404},
	} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(input.method, input.path, strings.NewReader(input.body)))
		if w.Code != input.want {
			t.Fatal(input, w.Code, w.Body)
		}
	}
	// The download is started from Service.ctx, not from the short POST request.
	started, release := make(chan struct{}), make(chan struct{})
	archive := zipBytes(t, map[string]string{"project/main.js": "source", "app/index.html": "<h1>Trip</h1>"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-release; _, _ = w.Write(archive) }))
	defer server.Close()
	s.Remote.entries = []Entry{{ID: "trip", Name: Text{"en": "Trip"}, PackageURL: server.URL, Size: int64(len(archive))}}
	ctx, cancel := context.WithCancel(t.Context())
	r := httptest.NewRequest("POST", Path+"/trip/install", strings.NewReader(`{}`)).WithContext(ctx)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	cancel()
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	<-started
	close(release)
	if settled(t, s, "trip").Installations["trip"].SpaceID == "" {
		t.Fatal("request cancellation stopped install")
	}
}
