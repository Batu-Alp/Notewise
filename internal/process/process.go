// Package process starts external programs that can be stopped completely.
package process

import (
	"context"
	"os/exec"
	"time"
)

// Command is like exec.CommandContext, but cancelling ctx also stops the
// programs that the command started. yt-dlp and the Python of a virtual
// environment do their work in a child process.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	setCancel(cmd)
	return cmd
}
