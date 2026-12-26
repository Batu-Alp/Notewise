//go:build !windows

package process

import (
	"os/exec"
	"runtime"
)

// OpenBrowser shows a page in the user's default browser.
func OpenBrowser(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Run()
	}
	return exec.Command("xdg-open", url).Run()
}
