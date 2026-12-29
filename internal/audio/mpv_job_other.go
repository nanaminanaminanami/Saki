//go:build !windows

package audio

import (
	"io"
	"os"
)

// tieToSaki does nothing outside Windows, which has job objects for this.
func tieToSaki(*os.Process) (io.Closer, error) {
	return nil, nil
}
