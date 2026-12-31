//go:build !windows

package discord

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
)

func dialDiscord(index int) (net.Conn, error) {
	name := "discord-ipc-" + strconv.Itoa(index)
	var last error = errNotRunning
	for _, key := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		dir := os.Getenv(key)
		if dir == "" {
			continue
		}
		for _, inside := range []string{"", "app/com.discordapp.Discord", "app/dev.vencord.Vesktop", "snap.discord"} {
			conn, err := net.DialTimeout("unix", filepath.Join(dir, inside, name), ipcTimeout)
			if err == nil {
				return conn, nil
			}
			last = err
		}
	}
	conn, err := net.DialTimeout("unix", "/tmp/"+name, ipcTimeout)
	if err == nil {
		return conn, nil
	}
	return nil, last
}
