//go:build unix

package kit

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReferenceFIFO(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe.md")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	next := filepath.Join(dir, "next.md")
	write(t, next, "NEXT")
	decl := filepath.Join(dir, "decl.txt")
	write(t, decl, fifo+"\n"+next+"\n")

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"=references", "DECL="+decl)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("reading a declared FIFO did not return within 5 s")
	}
	if err != nil {
		t.Fatalf("helper: %v", err)
	}
	want := strconv.Quote("") + " " + strconv.Quote("") + " " +
		strconv.Quote("[active reference skipped: not a regular file: "+fifo+"]") + "\n" +
		strconv.Quote(next) + " " + strconv.Quote("NEXT") + " " + strconv.Quote("") + "\n"
	if got := string(out); got != want {
		t.Fatalf("helper output:\n%s\nwant\n%s", got, strings.TrimSpace(want))
	}
}
