package player

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiongnemo/saki/internal/cachepaths"
	"github.com/xiongnemo/saki/internal/models"
	"github.com/xiongnemo/saki/internal/offline"
	"github.com/xiongnemo/saki/internal/subsonic"
)

func TestCachedTrackShowsOldCoverThenFetchesNewOne(t *testing.T) {
	service, requests, release, scope := newCoverFetchService(t)
	writeCoverFile(t, scope.OldCoverPath("cover-1"))

	if err := service.loadPlaylistAt(cachedPlaylist(), 0); err != nil {
		t.Fatal(err)
	}
	if got := service.State().CurrentTrack.Image; got != scope.OldCoverPath("cover-1") {
		t.Fatalf("cover while fetching = %q, want the old one", got)
	}
	close(release)

	want := scope.CoverPath("cover-1")
	deadline := time.Now().Add(5 * time.Second)
	for service.State().CurrentTrack.Image != want {
		if time.Now().After(deadline) {
			t.Fatalf("cover = %q, want %q", service.State().CurrentTrack.Image, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if data, err := os.ReadFile(want); err != nil || string(data) != "new cover" {
		t.Fatalf("cached cover = %q, %v", data, err)
	}

	service.Next()
	if got := service.State().CurrentTrack.Image; got != want {
		t.Fatalf("cover of the next track = %q, want the cached one", got)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("cover requests = %d, want 1", got)
	}
}

func TestCachedTrackDoesNotFetchCoverOffline(t *testing.T) {
	service, requests, release, _ := newCoverFetchService(t)
	close(release)
	service.SetCatalog(offline.NewRouter(service.client, nil, models.ConnectionModeOffline))

	if err := service.loadPlaylistAt(cachedPlaylist(), 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := requests.Load(); got != 0 {
		t.Fatalf("cover requests while offline = %d, want 0", got)
	}
}

func newCoverFetchService(t *testing.T) (*Service, *atomic.Int32, chan struct{}, cachepaths.Scope) {
	t.Helper()
	requests, release := &atomic.Int32{}, make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/getCoverArt" {
			return
		}
		requests.Add(1)
		<-release
		_, _ = w.Write([]byte("new cover"))
	}))
	t.Cleanup(server.Close)
	client := subsonic.NewClient(server.Client())
	client.Configure(coverCacheConfig(server.URL, "library"))
	service := New(client, newFakeAudio(), newFakeMedia())
	t.Cleanup(func() { _ = service.Close() })
	cacheRoot := t.TempDir()
	service.SetCacheRoot(cacheRoot)
	audioPath := filepath.Join(t.TempDir(), "song.audio")
	writeCoverFile(t, audioPath)
	service.SetStreamSourceResolver(func(context.Context, string) (string, error) { return audioPath, nil })
	return service, requests, release, cachepaths.NewScope(cacheRoot, "nemo", server.URL, "library")
}

func cachedPlaylist() models.Playlist {
	return models.Playlist{Entries: []models.Song{
		{ID: "song-1", CoverArt: "cover-1"},
		{ID: "song-2", CoverArt: "cover-1"},
	}}
}

func writeCoverFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
}
