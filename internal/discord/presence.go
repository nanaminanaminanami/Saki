package discord

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/xiongnemo/saki/internal/models"
)

// DefaultAppID is the Discord application whose name and icon the status
// carries. It is public. Another one can be set in the settings.
const DefaultAppID = "1588065652399411323"

// Off in the settings turns the status off even with a DefaultAppID.
const Off = "off"

const (
	pollEvery    = time.Second
	retryEvery   = 15 * time.Second
	imageTimeout = 5 * time.Second
	// Discord takes five updates in 20 seconds and drops the rest.
	updateWindow = 20 * time.Second
	updateLimit  = 5
	// A position this far from where the status says it is was a seek or a stall.
	maxDrift = 3 * time.Second
)

// How much of the status to leave out, for Discord versions that refuse it.
const (
	leaveNothing = iota
	leaveName
	leaveNameAndImage
)

// Presence keeps the Discord status in step with the player.
type Presence struct {
	state func() models.CurrentState
	image func(ctx context.Context, albumID string) (string, error)
	dial  func(index int) (net.Conn, error)
	now   func() time.Time

	mu     sync.Mutex
	appID  string
	status string

	// The rest belongs to the goroutine of Run.
	client   *client
	usedID   string
	tried    time.Time
	sent     []time.Time
	shown    string // track ID in the status, or empty
	shownAt  time.Time
	seen     string // track ID at the last look
	leave    int
	images   map[string]string
	finished chan struct{}
}

// New makes a Presence. image looks up the public address of an album's cover.
func New(state func() models.CurrentState, image func(ctx context.Context, albumID string) (string, error)) *Presence {
	return &Presence{
		state:    state,
		image:    image,
		dial:     dialDiscord,
		now:      time.Now,
		images:   map[string]string{},
		finished: make(chan struct{}),
	}
}

// SetAppID takes the setting: an application ID, Off, or empty for the default.
func (p *Presence) SetAppID(setting string) {
	setting = strings.TrimSpace(setting)
	switch {
	case strings.EqualFold(setting, Off):
		setting = ""
	case setting == "":
		setting = DefaultAppID
	}
	p.mu.Lock()
	p.appID = setting
	p.mu.Unlock()
}

// Status says in a few words how it goes, for the settings page.
func (p *Presence) Status() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.appID == "" {
		return "off"
	}
	if p.status == "" {
		return "starting"
	}
	return p.status
}

func (p *Presence) setStatus(status string) {
	p.mu.Lock()
	p.status = status
	p.mu.Unlock()
}

// Run works until ctx ends, then takes the status away.
func (p *Presence) Run(ctx context.Context) {
	defer close(p.finished)
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			p.hangUp()
			return
		case <-ticker.C:
			p.step(ctx)
		}
	}
}

// Wait returns when Run has cleaned up, or after a second.
func (p *Presence) Wait() {
	select {
	case <-p.finished:
	case <-time.After(time.Second):
	}
}

func (p *Presence) step(ctx context.Context) {
	p.mu.Lock()
	appID := p.appID
	p.mu.Unlock()
	if appID != p.usedID {
		p.hangUp()
		p.usedID, p.tried, p.leave = appID, time.Time{}, leaveNothing
	}
	if appID == "" {
		return
	}
	if p.client != nil && p.client.gone() {
		p.client, p.shown = nil, ""
	}
	if p.client != nil {
		select {
		case why := <-p.client.rejected:
			p.setStatus("Discord refused: " + why)
			if p.leave < leaveNameAndImage {
				p.leave++
				p.shown = ""
			}
		default:
		}
	}

	state := p.state()
	if state.CurrentTrack == nil || !state.Playing {
		p.seen = ""
		if p.shown != "" && p.client != nil && p.mayUpdate() && p.client.show(nil) == nil {
			p.shown = ""
		}
		return
	}
	track := *state.CurrentTrack
	if p.seen != track.ID { // skipping through a queue should not use up the updates
		p.seen = track.ID
		p.leave = min(p.leave, leaveName) // one refused picture says nothing about the next
		return
	}
	now := p.now()
	start := now.Add(-time.Duration(state.Position * float64(time.Second)))
	if p.shown == track.ID && (state.Buffering || start.Sub(p.shownAt).Abs() <= maxDrift) {
		return
	}
	if p.client == nil && !p.connect(appID) {
		return
	}
	if !p.mayUpdate() {
		return
	}
	status := describe(track, start, p.imageFor(ctx, track.AlbumID))
	if p.leave >= leaveName {
		status.Name = ""
	}
	if p.leave >= leaveNameAndImage {
		status.Assets = nil
	}
	if err := p.client.show(status); err != nil {
		p.client.close()
		return
	}
	p.shown, p.shownAt = track.ID, start
	if p.leave < leaveNameAndImage {
		p.setStatus("connected")
	}
}

func (p *Presence) connect(appID string) bool {
	now := p.now()
	if !p.tried.IsZero() && now.Sub(p.tried) < retryEvery {
		return false
	}
	p.tried = now
	client, err := connect(p.dial, appID)
	if err != nil {
		p.setStatus(err.Error())
		return false
	}
	p.client = client
	p.setStatus("connected")
	return true
}

// mayUpdate counts an update if there is room for one.
func (p *Presence) mayUpdate() bool {
	now := p.now()
	for len(p.sent) > 0 && now.Sub(p.sent[0]) >= updateWindow {
		p.sent = p.sent[1:]
	}
	if len(p.sent) >= updateLimit {
		return false
	}
	p.sent = append(p.sent, now)
	return true
}

func (p *Presence) imageFor(ctx context.Context, albumID string) string {
	if albumID == "" || p.image == nil {
		return ""
	}
	if link, ok := p.images[albumID]; ok {
		return link
	}
	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	link, err := p.image(ctx, albumID)
	if err != nil {
		return "" // asked again with the next track of the album
	}
	link = publicImage(link)
	p.images[albumID] = link
	return link
}

func (p *Presence) hangUp() {
	if p.client == nil {
		return
	}
	if p.shown != "" {
		_ = p.client.show(nil)
	}
	p.client.close()
	p.client, p.shown = nil, ""
}
