package audio

import (
	"context"

	"github.com/xiongnemo/saki/internal/models"
)

type EventType int

const (
	EventPosition EventType = iota
	EventCompleted
	EventError
	EventBuffering
	EventBufferProgress
	EventFormat
	// EventPaused: playback was paused or resumed, maybe from outside Saki.
	EventPaused
	// EventCommand: the player's owner is asked to do Event.Command.
	EventCommand
)

// Command is a media button pressed outside Saki that reached the player.
type Command string

const (
	CommandNext     Command = "next"
	CommandPrevious Command = "previous"
	CommandStop     Command = "stop"
	CommandPlay     Command = "play"
	CommandToggle   Command = "toggle"
)

type LoadRequest struct {
	URI             string
	TrackID         string
	DurationSeconds float64
	// CoverPath is the track's cover on disk, or empty.
	CoverPath string
}

type Event struct {
	Type            EventType
	Position        float64
	Duration        float64
	Err             error
	Buffering       bool
	BufferedSeconds float64
	BufferedBytes   int64
	TotalBytes      int64
	AudioInfo       models.AudioInfo
	Command         Command
}

type Backend interface {
	Load(ctx context.Context, request LoadRequest) error
	Play() error
	Pause() error
	Stop() error
	Seek(position float64) error
	SetVolume(volume float64) error
	Position() float64
	Duration() float64
	IsPlaying() bool
	IsPaused() bool
	Events() <-chan Event
	Close() error
}
