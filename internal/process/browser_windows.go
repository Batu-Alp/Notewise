package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// OpenBrowser shows a page in the user's default browser. The browser leaves
// the job of StopChildrenOnExit, so it stays open when Notewise stops.
func OpenBrowser(url string) error {
	rundll32 := filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe")
	cmd := exec.Command(rundll32, "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
	return cmd.Run()
}
