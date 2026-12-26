// Package processtest replaces external programs in tests. A copy of the test
// program gets the name of the tool and then behaves like it, so the real way
// of starting a program is tested without the tool.
package processtest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Programs has the behavior of each tool. An error ends it with exit code 1
// and is written to its standard error.
type Programs map[string]func(args []string) error

// Main is for a package's TestMain. It does not return.
func Main(m *testing.M, programs Programs) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	program, ok := programs[name]
	if !ok {
		os.Exit(m.Run())
	}
	if err := program(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// Path returns the path of a program that was given to Main.
func Path(t *testing.T, name string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	path := filepath.Join(t.TempDir(), name+".exe")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

// Value returns the argument after an option, or "".
func Value(args []string, option string) string {
	if i := slices.Index(args, option); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}
