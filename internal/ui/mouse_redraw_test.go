package ui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Every consumed mouse event redraws the whole screen, so moving the mouse over
// a page on top must not be consumed: the redraws would hold up key presses.
func TestMouseMovesOverPagesOnTopDoNotRedraw(t *testing.T) {
	pages := []struct {
		name  string
		open  func(*App)
		close func(*App)
	}{
		{"command palette", (*App).showCommandPalette, func(a *App) { a.commandPalette.closePalette() }},
		{"help", (*App).showHelpOverlay, func(a *App) { a.helpOverlay.close() }},
		{"now playing", func(a *App) { a.showNowPlaying(false) }, (*App).closeNowPlaying},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			screen.SetSize(120, 40)
			app, _ := newOverlayTestApp()
			var draws atomic.Int32
			app.app.SetScreen(screen).SetRoot(app.pages, true).EnableMouse(true).SetMouseCapture(app.handleMouseCapture)
			app.app.SetAfterDrawFunc(func(tcell.Screen) { draws.Add(1) })
			done := make(chan struct{})
			go func() {
				defer close(done)
				_ = app.app.Run()
			}()
			defer func() {
				app.app.Stop()
				<-done
			}()

			moves := func(when string) {
				app.app.QueueUpdate(func() {})
				before := draws.Load()
				for x := range 100 {
					screen.InjectMouse(x, 15, tcell.ButtonNone, tcell.ModNone)
					if x%5 == 4 {
						time.Sleep(time.Millisecond)
					}
				}
				time.Sleep(50 * time.Millisecond)
				if got := draws.Load() - before; got != 0 {
					t.Errorf("%d redraws from moving the mouse %s", got, when)
				}
			}
			app.app.QueueUpdateDraw(func() { page.open(app) })
			moves("while the page is open")
			app.app.QueueUpdateDraw(func() { page.close(app) })
			moves("after it closed")
		})
	}
}
