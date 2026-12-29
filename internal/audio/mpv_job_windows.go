//go:build windows

package audio

import (
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// mpvJob is a job object that ends its processes when its last handle closes.
// Windows closes Saki's handle however Saki ends, so mpv cannot outlive it.
type mpvJob struct {
	handle windows.Handle
}

func (j mpvJob) Close() error {
	return windows.CloseHandle(j.handle)
}

// tieToSaki makes Windows end process, and what it starts, together with Saki
// or when the returned closer is closed.
func tieToSaki(process *os.Process) (io.Closer, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}

	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(process.Pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	defer windows.CloseHandle(handle)
	if err := windows.AssignProcessToJobObject(job, handle); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	return mpvJob{handle: job}, nil
}
