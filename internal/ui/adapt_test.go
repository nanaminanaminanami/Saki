package ui

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/xiongnemo/saki/internal/models"
)

func drawAt(t *testing.T, view tview.Primitive, width, height int) (tcell.SimulationScreen, []string) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)
	view.SetRect(0, 0, width, height)
	view.Draw(screen)
	lines := make([]string, height)
	for y := range lines {
		for x := 0; x < width; x++ {
			r, _, _, _ := screen.GetContent(x, y)
			lines[y] += string(r)
		}
	}
	return screen, lines
}

func twoFieldForm() *tview.Form {
	form := tview.NewForm().
		AddInputField("First", "one", 72, nil, nil).
		AddInputField("Second", "two", 72, nil, nil).
		AddButton("Go", nil)
	form.SetBorder(true)
	styleForm(form)
	return form
}

func TestFocusedFormFieldIsMarked(t *testing.T) {
	form := twoFieldForm()
	app := tview.NewApplication().SetFocus(form)
	press := func(key tcell.Key) {
		form.InputHandler()(tcell.NewEventKey(key, 0, tcell.ModNone), func(p tview.Primitive) { app.SetFocus(p) })
	}
	marked := func() string {
		_, lines := drawAt(t, center(form, 104, 9), 60, 12)
		found := ""
		for _, line := range lines {
			if strings.ContainsRune(line, focusMarker) {
				found += strings.Fields(strings.SplitN(line, string(focusMarker), 2)[1])[0]
			}
		}
		return found
	}
	if got := marked(); got != "First" {
		t.Fatalf("marked %q, want First", got)
	}
	press(tcell.KeyDown)
	if got := marked(); got != "Second" {
		t.Fatalf("after down: marked %q, want Second", got)
	}
	press(tcell.KeyUp)
	if got := marked(); got != "First" {
		t.Fatalf("after up: marked %q, want First", got)
	}
}

func TestFormStaysInsideNarrowScreen(t *testing.T) {
	_, lines := drawAt(t, center(twoFieldForm(), 104, 9), 40, 9)
	for y, line := range lines {
		if last := []rune(line)[39]; !strings.ContainsRune("│║┐╗┘╝", last) {
			t.Fatalf("line %d ends in %q, want the border: %q", y, last, line)
		}
	}
}

func TestMainLayoutHidesQueueWhenNarrow(t *testing.T) {
	app := &App{app: tview.NewApplication(), help: newControlsHelpView(), status: newPlayingView(), cover: newCoverPreview()}
	app.queue = app.newList(appFocusQueue)
	app.queue.SetBorder(true).SetTitle("Queue")
	content := tview.NewBox().SetBorder(true).SetTitle("Content")
	left := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(content, 0, 1, true).AddItem(app.status, playingPanelHeight, 0, false).AddItem(app.help, controlsHeight, 0, false)
	layout := newMainLayout(app, left, newQueueSidePanel(app.queue, app.cover))
	shows := func(width, height int) (content, queue, controls bool) {
		_, lines := drawAt(t, layout, width, height)
		all := strings.Join(lines, "\n")
		return strings.Contains(all, "Content"), strings.Contains(all, "Queue"), strings.Contains(all, "Controls")
	}
	if c, q, h := shows(120, 40); !c || !q || !h {
		t.Fatalf("wide: content %v queue %v controls %v", c, q, h)
	}
	if c, q, h := shows(50, 18); !c || q || h {
		t.Fatalf("narrow: content %v queue %v controls %v", c, q, h)
	}
	app.focusTarget = appFocusQueue
	if c, q, _ := shows(50, 18); c || !q {
		t.Fatalf("narrow with queue focused: content %v queue %v", c, q)
	}
}

func TestApplyColors(t *testing.T) {
	t.Cleanup(func() { applyColors(models.ColorsSaki, "") })
	applyColors(models.ColorsAuto, "accent=#c76b84, nonsense, text=, other=#123456")
	if uiAccent != tcell.GetColor("#c76b84") || uiText != tcell.ColorDefault || uiBackground != tcell.ColorDefault {
		t.Fatalf("accent %v text %v background %v", uiAccent, uiText, uiBackground)
	}
	applyColors(models.ColorsAuto, "accent=#202060")
	if uiOnAccent != tcell.NewRGBColor(255, 255, 255) {
		t.Fatalf("text on a dark accent = %v, want white", uiOnAccent)
	}
	applyColors(models.ColorsSaki, "accent=#c76b84")
	if uiAccent != tcell.GetColor("#00d1d1") {
		t.Fatalf("Saki's own palette was overridden: %v", uiAccent)
	}
}

func TestHostCoverIsReportedUnlessCovered(t *testing.T) {
	dir := t.TempDir()
	picture, report := filepath.Join(dir, "cover.png"), filepath.Join(dir, "report.json")
	file, err := os.Create(picture)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	t.Setenv(coverFileEnv, report)
	hostCoverLast = nil

	cover := newCoverPreviewWithRenderer(coverRendererHost)
	cover.SetState(models.CurrentState{CurrentTrack: &models.Song{ID: "1", Image: picture}})
	read := func() hostCover {
		data, err := os.ReadFile(report)
		if err != nil {
			t.Fatal(err)
		}
		var got hostCover
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	screen, _ := drawAt(t, cover, 20, 10)
	finishInlineCovers(screen, cover)
	if got := read(); got != (hostCover{Path: picture, X: 1, Y: 1, Width: 18, Height: 8, Cover: picture}) {
		t.Fatalf("reported %+v", got)
	}
	screen, _ = drawAt(t, cover, 20, 10)
	screen.SetContent(5, 5, 'x', nil, tcell.StyleDefault)
	finishInlineCovers(screen, cover)
	if got := read(); got.Path != "" {
		t.Fatalf("a covered picture was reported: %+v", got)
	} else if got.Cover != picture {
		t.Fatalf("the current cover is missing while it is not shown: %+v", got)
	}
	// Not drawn at all, as on the album list of a narrow screen.
	hostCoverLast = nil
	finishInlineCovers(screen, cover)
	if got := read(); got != (hostCover{Cover: picture}) {
		t.Fatalf("reported %+v without a place", got)
	}
}
