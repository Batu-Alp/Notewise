package process

import (
	"os"
	"os/exec"
	"testing"
)

func TestKilledParentStopsChildren(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "NOTEWISE_TEST_ROLE=job parent")
	address := startParent(t, cmd)
	if err := cmd.Process.Kill(); err != nil { // only the parent
		t.Fatal(err)
	}
	_ = cmd.Wait()
	waitUntilGone(t, address)
}
