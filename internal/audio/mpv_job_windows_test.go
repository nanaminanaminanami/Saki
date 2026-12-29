//go:build windows

package audio

import (
	"os/exec"
	"testing"
	"time"
)

func TestTieToSakiEndsProcessWhenClosed(t *testing.T) {
	cmd := exec.Command("ping", "-n", "60", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	job, err := tieToSaki(cmd.Process)
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	if err := job.Close(); err != nil {
		t.Fatal(err)
	}

	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process outlived its job")
	}
}
