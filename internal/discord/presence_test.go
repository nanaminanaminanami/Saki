package discord

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/saki/internal/models"
)

// fakeDiscord answers like the app does and hands over what it was sent.
type fakeDiscord struct {
	hello   chan map[string]any
	updates chan map[string]any
	refuse  func(activity map[string]any) string
}

func (f *fakeDiscord) dial(index int) (net.Conn, error) {
	if index != 1 { // not the first one, as when another program holds that
		return nil, errors.New("nobody here")
	}
	ours, theirs := net.Pipe()
	go func() {
		server := &client{conn: theirs}
		for {
			op, data, err := readFrame(theirs)
			if err != nil {
				return
			}
			var got map[string]any
			_ = json.Unmarshal(data, &got)
			if op == opHandshake {
				f.hello <- got
				_ = server.send(opFrame, message{Command: "DISPATCH", Event: "READY"})
				continue
			}
			args := got["args"].(map[string]any)
			activity, _ := args["activity"].(map[string]any)
			if f.refuse != nil && activity != nil {
				if why := f.refuse(activity); why != "" {
					_ = server.send(opFrame, map[string]any{"cmd": "SET_ACTIVITY", "evt": "ERROR", "data": map[string]any{"code": 4000, "message": why}})
					continue
				}
			}
			f.updates <- activity
		}
	}()
	return ours, nil
}

func newFake() *fakeDiscord {
	return &fakeDiscord{hello: make(chan map[string]any, 4), updates: make(chan map[string]any, 16)}
}

func next(t *testing.T, from chan map[string]any) map[string]any {
	t.Helper()
	select {
	case got := <-from:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("nothing reached Discord")
		return nil
	}
}

func none(t *testing.T, from chan map[string]any) {
	t.Helper()
	select {
	case got := <-from:
		t.Fatalf("unexpected update: %v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func setup(fake *fakeDiscord, state *models.CurrentState) (*Presence, *time.Time) {
	now := time.UnixMilli(1_800_000_000_000)
	p := New(func() models.CurrentState { return *state }, func(_ context.Context, albumID string) (string, error) {
		return "https://covers.example.net/share/img/" + albumID + "?size=600", nil
	})
	p.dial = fake.dial
	p.now = func() time.Time { return now }
	p.SetAppID("123")
	return p, &now
}

func TestStatusFollowsThePlayer(t *testing.T) {
	fake := newFake()
	state := models.CurrentState{Playing: true, Position: 10, CurrentTrack: &models.Song{ID: "1", AlbumID: "al", Title: "緋色月下", Artist: "EastNewSound", Album: "Lunatic Dawn", Duration: 240}}
	p, now := setup(fake, &state)
	ctx := context.Background()

	p.step(ctx) // sees the track
	none(t, fake.updates)
	p.step(ctx) // still the same one: show it
	if got := next(t, fake.hello); got["client_id"] != "123" {
		t.Fatalf("handshake = %v", got)
	}
	got := next(t, fake.updates)
	if got["type"] != 2.0 || got["status_display_type"] != 1.0 || got["name"] != "EastNewSound" || got["state"] != "EastNewSound" || got["details"] != "緋色月下" {
		t.Fatalf("activity = %v", got)
	}
	times := got["timestamps"].(map[string]any)
	if start := now.Add(-10 * time.Second).UnixMilli(); times["start"] != float64(start) || times["end"] != float64(start+240_000) {
		t.Fatalf("timestamps = %v", times)
	}
	pictures := got["assets"].(map[string]any)
	if pictures["large_image"] != "https://covers.example.net/share/img/al?size=600" || pictures["large_text"] != "Lunatic Dawn" {
		t.Fatalf("assets = %v", pictures)
	}

	*now = now.Add(5 * time.Second)
	state.Position = 15
	p.step(ctx)
	none(t, fake.updates) // nothing new

	state.Position = 100
	p.step(ctx) // a seek
	if got := next(t, fake.updates)["timestamps"].(map[string]any)["start"]; got != float64(now.Add(-100*time.Second).UnixMilli()) {
		t.Fatalf("start after a seek = %v", got)
	}

	state.Playing = false
	p.step(ctx)
	if got := next(t, fake.updates); got != nil {
		t.Fatalf("paused: activity = %v, want none", got)
	}
	p.step(ctx)
	none(t, fake.updates)
}

func TestSkippingDoesNotFloodDiscord(t *testing.T) {
	fake := newFake()
	state := models.CurrentState{Playing: true, CurrentTrack: &models.Song{ID: "0", Title: "aa", Artist: "bb"}}
	p, now := setup(fake, &state)
	for i := 0; i < 10; i++ { // passing by
		state.CurrentTrack = &models.Song{ID: string(rune('a' + i)), Title: "aa", Artist: "bb"}
		p.step(context.Background())
	}
	none(t, fake.updates)
	for i := 0; i < 10; i++ { // staying a second on each
		state.CurrentTrack = &models.Song{ID: string(rune('A' + i)), Title: "aa", Artist: "bb"}
		p.step(context.Background())
		p.step(context.Background())
	}
	time.Sleep(50 * time.Millisecond)
	if got := len(fake.updates); got != updateLimit {
		t.Fatalf("%d updates in one moment, want %d", got, updateLimit)
	}
	for len(fake.updates) > 0 {
		<-fake.updates
	}
	*now = now.Add(updateWindow)
	p.step(context.Background())
	next(t, fake.updates) // the last track gets its turn
}

func TestOlderDiscordWithoutNames(t *testing.T) {
	fake := newFake()
	fake.refuse = func(activity map[string]any) string {
		if activity["name"] != nil {
			return `"name" is not allowed`
		}
		return ""
	}
	state := models.CurrentState{Playing: true, CurrentTrack: &models.Song{ID: "1", Title: "Title", Artist: "Artist"}}
	p, _ := setup(fake, &state)
	for i := 0; i < 20 && len(fake.updates) == 0; i++ {
		p.step(context.Background())
		time.Sleep(10 * time.Millisecond)
	}
	got := next(t, fake.updates)
	if got["name"] != nil || got["state"] != "Artist" || got["status_display_type"] != 1.0 {
		t.Fatalf("activity = %v", got)
	}
}

func TestOffAndGone(t *testing.T) {
	fake := newFake()
	state := models.CurrentState{Playing: true, CurrentTrack: &models.Song{ID: "1", Title: "Title", Artist: "Artist"}}
	p, now := setup(fake, &state)
	ctx := context.Background()
	p.step(ctx)
	p.step(ctx)
	next(t, fake.updates)

	p.client.close() // Discord was quit
	<-p.client.done
	p.step(ctx)
	none(t, fake.updates)
	*now = now.Add(retryEvery)
	p.step(ctx)
	next(t, fake.updates) // and started again

	p.SetAppID(Off)
	p.step(ctx)
	if got := next(t, fake.updates); got != nil {
		t.Fatalf("turned off: activity = %v, want none", got)
	}
	if p.Status() != "off" {
		t.Fatalf("status = %q", p.Status())
	}
}

func TestAppIDSetting(t *testing.T) {
	p := New(nil, nil)
	for setting, want := range map[string]string{"": DefaultAppID, " 42 ": "42", "off": "", "Off": ""} {
		p.SetAppID(setting)
		if p.appID != want {
			t.Errorf("setting %q gives app ID %q, want %q", setting, p.appID, want)
		}
	}
}

func TestPublicImage(t *testing.T) {
	long := strings.Repeat("x", 230)
	for link, want := range map[string]string{
		"https://pc.tail1234.ts.net:8443/share/img/abc?size=600": "https://pc.tail1234.ts.net:8443/share/img/abc?size=600",
		"http://pc.tail1234.ts.net/share/img/abc":                "",
		"https://localhost:4533/share/img/abc":                   "",
		"https://music-pc:4533/share/img/abc":                    "",
		"https://192.168.1.5/share/img/abc":                      "",
		"https://100.101.102.103/share/img/abc":                  "",
		"https://nas.local/share/img/abc":                        "",
		"":                                                       "",
		"https://a.net/" + long + "?size=6000000":                "https://a.net/" + long,
		"https://a.net/" + long + long:                           "",
	} {
		if got := publicImage(link); got != want {
			t.Errorf("publicImage(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestFitText(t *testing.T) {
	if got := fitText("Z", ""); len([]rune(got)) != 2 {
		t.Errorf("one letter became %q, which Discord refuses", got)
	}
	if got := fitText(strings.Repeat("あ", 200), ""); len([]rune(got)) != maxText || !strings.HasSuffix(got, "…") {
		t.Errorf("long text became %d characters", len([]rune(got)))
	}
	if got := fitText("  ", "Unknown artist"); got != "Unknown artist" {
		t.Errorf("empty text became %q", got)
	}
}
