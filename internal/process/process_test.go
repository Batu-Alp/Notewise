package process

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestMain lets the test program play the parent and the child.
func TestMain(m *testing.M) {
	switch os.Getenv("NOTEWISE_TEST_ROLE") {
	case "parent", "job parent":
		if os.Getenv("NOTEWISE_TEST_ROLE") == "job parent" && StopChildrenOnExit() != nil {
			os.Exit(1)
		}
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "NOTEWISE_TEST_ROLE=child")
		child.Stdout = os.Stdout
		_ = child.Run()
	case "child":
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		fmt.Println(listener.Addr())
		time.Sleep(time.Minute)
	default:
		os.Exit(m.Run())
	}
}

func TestCancelStopsChildren(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := Command(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "NOTEWISE_TEST_ROLE=parent")
	address := startParent(t, cmd)
	cancel()
	_ = cmd.Wait()
	waitUntilGone(t, address)
}

// startParent returns the address on which the child of cmd listens.
func startParent(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(stdout)
	if !lines.Scan() {
		t.Fatal("the child did not start")
	}
	return lines.Text()
}

func waitUntilGone(t *testing.T, address string) {
	t.Helper()
	for range 50 {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			return
		}
		conn.Close()
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the child is still running")
}
