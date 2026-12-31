package audio

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/xiongnemo/saki/internal/models"
)

func TestMPVEndFileCompletesOnlyFinishedTracks(t *testing.T) {
	tests := []struct {
		reason    string
		completed bool
	}{
		{reason: "eof", completed: true},
		{reason: "error", completed: true},
		{reason: "stop", completed: false},
		{reason: "quit", completed: false},
		{reason: "redirect", completed: false},
	}
	for _, tt := range tests {
		t.Run(tt.reason, func(t *testing.T) {
			backend := NewMPVBackend(models.Settings{})
			backend.loaded = true
			backend.paused = false

			backend.handleMessage(map[string]any{"event": "end-file", "reason": tt.reason})

			completed := false
			select {
			case event := <-backend.Events():
				completed = event.Type == EventCompleted
			default:
			}
			if completed != tt.completed {
				t.Fatalf("completed = %v, want %v", completed, tt.completed)
			}
			if playing := backend.IsPlaying(); playing == tt.completed {
				t.Fatalf("playing = %v after reason %q", playing, tt.reason)
			}
		})
	}
}

func TestMPVLoadHandsOverTheCover(t *testing.T) {
	for _, tt := range []struct{ cover, want string }{
		{"/covers/a.jpg", `["set_property","cover-art-files",["/covers/a.jpg"]]`},
		{"", `["set_property","cover-art-files",[]]`},
	} {
		ours, mpv := net.Pipe()
		backend := NewMPVBackend(models.Settings{})
		backend.conn = ours
		lines := make(chan string, 2)
		go func() {
			scanner := bufio.NewScanner(mpv)
			for scanner.Scan() {
				lines <- scanner.Text()
			}
		}()
		if err := backend.Load(context.Background(), LoadRequest{URI: "song.audio", CoverPath: tt.cover}); err != nil {
			t.Fatal(err)
		}
		if got := <-lines; !strings.Contains(got, tt.want) {
			t.Fatalf("first command = %s, want %s", got, tt.want)
		}
		if got := <-lines; !strings.Contains(got, `"loadfile","song.audio","replace"`) {
			t.Fatalf("second command = %s, want loadfile", got)
		}
		_ = ours.Close()
		_ = mpv.Close()
	}
}
