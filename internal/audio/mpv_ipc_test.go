package audio

import (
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
