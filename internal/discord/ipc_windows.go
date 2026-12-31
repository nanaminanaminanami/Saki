//go:build windows

package discord

import (
	"net"
	"strconv"

	"github.com/Microsoft/go-winio"
)

func dialDiscord(index int) (net.Conn, error) {
	timeout := ipcTimeout
	return winio.DialPipe(`\\.\pipe\discord-ipc-`+strconv.Itoa(index), &timeout)
}
