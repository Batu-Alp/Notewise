package process

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// StopChildrenOnExit makes Windows stop every program started from now on when
// this process ends, even if it is killed or crashes. Otherwise a transcription
// would go on and keep the GPU busy.
func StopChildrenOnExit() error {
	// Children join the job of their parent. The handle is left open on
	// purpose: the job ends when this process does.
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create job object: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
				windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK, // for OpenBrowser
		},
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, windows.CurrentProcess())
	}
	if err != nil {
		windows.CloseHandle(job)
		return fmt.Errorf("set up job object: %w", err)
	}
	return nil
}
