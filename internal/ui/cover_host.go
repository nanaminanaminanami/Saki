package ui

import (
	"encoding/json"
	"os"
	"sync"
)

// coverFileEnv names a file for the "host" cover renderer. A program that shows
// Saki in a part of its own screen cannot pass terminal images through, so Saki
// writes there which picture belongs where, in cells, and the host draws it. An
// empty path means no picture there. The file also names the current track's
// cover, for hosts that show it on their own.
const coverFileEnv = "SAKI_COVER_FILE"

type hostCover struct {
	Path   string `json:"path"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Cover is the current track's cover, whether or not Saki shows it now.
	Cover string `json:"cover"`
}

var (
	hostCoverMu   sync.Mutex
	hostCoverLast *hostCover
)

func (v *coverPreview) currentCoverPath() string {
	if v.state.CurrentTrack == nil {
		return ""
	}
	return localCoverPath(v.state.CurrentTrack.Image)
}

func (v *coverPreview) hostCover(request *inlineCoverRequest) hostCover {
	path := v.currentCoverPath()
	if path == "" {
		return hostCover{}
	}
	return hostCover{Path: path, X: request.x, Y: request.y, Width: request.width, Height: request.height}
}

// reportHostCover writes the file when something changed. A failed write is
// tried again on the next draw.
func reportHostCover(cover hostCover) {
	path := os.Getenv(coverFileEnv)
	if path == "" {
		return
	}
	hostCoverMu.Lock()
	defer hostCoverMu.Unlock()
	if hostCoverLast != nil && *hostCoverLast == cover {
		return
	}
	data, err := json.Marshal(cover)
	if err != nil {
		return
	}
	temporary := path + ".new"
	if os.WriteFile(temporary, data, 0o600) != nil || os.Rename(temporary, path) != nil {
		return
	}
	hostCoverLast = &cover
}
