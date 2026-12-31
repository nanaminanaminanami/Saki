package discord

import (
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/xiongnemo/saki/internal/models"
)

const (
	typeListening = 2
	// statusShowsState makes the line under the name in member lists read
	// "Listening to <state>", and state is the artist.
	statusShowsState = 1

	maxText  = 128
	maxImage = 256
)

type activity struct {
	Name          string      `json:"name,omitempty"`
	Type          int         `json:"type"`
	StatusDisplay int         `json:"status_display_type"`
	Details       string      `json:"details"`
	State         string      `json:"state"`
	Timestamps    *timestamps `json:"timestamps,omitempty"`
	Assets        *assets     `json:"assets,omitempty"`
	Instance      bool        `json:"instance"`
}

type timestamps struct {
	Start int64 `json:"start"`
	End   int64 `json:"end,omitempty"`
}

type assets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
}

// describe turns a track that started at start into a status. The artist is
// both the name of what is listened to and the second line.
func describe(track models.Song, start time.Time, image string) *activity {
	artist := fitText(track.Artist, "Unknown artist")
	status := &activity{
		Name:          artist,
		Type:          typeListening,
		StatusDisplay: statusShowsState,
		Details:       fitText(track.Title, "Unknown title"),
		State:         artist,
		Timestamps:    &timestamps{Start: start.UnixMilli()},
	}
	if track.Duration > 0 {
		status.Timestamps.End = start.Add(time.Duration(track.Duration) * time.Second).UnixMilli()
	}
	if image != "" {
		status.Assets = &assets{LargeImage: image, LargeText: fitText(track.Album, "Unknown album")}
	}
	return status
}

// fitText keeps text within what Discord takes: 2 to 128 characters.
func fitText(text, fallback string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		text = fallback
	}
	runes := []rune(text)
	if len(runes) > maxText {
		return string(runes[:maxText-1]) + "…"
	}
	if len(runes) < 2 {
		return text + "\u200b"
	}
	return text
}

// publicImage returns link if Discord's servers can fetch it, or nothing. They
// load the picture themselves, so an address inside a home or a tailnet is of no
// use to them, and would only tell others about it.
func publicImage(link string) string {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil || parsed.Scheme != "https" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if address := net.ParseIP(host); address != nil {
		if !address.IsGlobalUnicast() || address.IsPrivate() || inTailnet(address) {
			return ""
		}
	} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".internal") {
		return ""
	}
	if text := parsed.String(); len(text) <= maxImage {
		return text
	}
	parsed.RawQuery = ""
	if text := parsed.String(); len(text) <= maxImage {
		return text
	}
	return ""
}

// inTailnet reports 100.64.0.0/10, which Tailscale and carriers use.
func inTailnet(address net.IP) bool {
	four := address.To4()
	return four != nil && four[0] == 100 && four[1]&0xc0 == 64
}
