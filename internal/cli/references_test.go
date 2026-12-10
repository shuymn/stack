package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/shuymn/stack/internal/paths"
)

// sessionStartReferences pipes payload into `stack hook claude session-start-references`.
func sessionStartReferences(
	t *testing.T,
	home string,
	env map[string]string,
	payload string,
) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"hook", "claude", "session-start-references"}, Env{
		Stdin:  strings.NewReader(payload),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(k string) string { return env[k] },
		Home:   home,
	})
	return result{code, stdout.String(), stderr.String()}
}

// hookLine is the one JSON line a SessionStart hook prints for text.
func hookLine(t *testing.T, text string) string {
	t.Helper()
	var ctx bytes.Buffer
	enc := json.NewEncoder(&ctx)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(text); err != nil {
		t.Fatal(err)
	}
	return `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":` +
		strings.TrimSuffix(ctx.String(), "\n") + "}}\n"
}

const compactPayload = `{"session_id":"s1","source":"compact"}`

// L15: the command prints one compact output line, uses the defaults on a broken config, and
// prints nothing on an undecodable payload.
func TestSessionStartReferences(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"STACK_SESSION_ID": "s1"}
	if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK {
		t.Fatalf("kit open = %+v", r)
	}
	ref := filepath.Join(t.TempDir(), "guide.md")
	writeFile(t, ref, []byte("GUIDE <body> & more\n"))
	kitDir := filepath.Join(home, ".local", "state", "stack", "kits", "demo")
	writeFile(t, filepath.Join(kitDir, "active-references.txt"), []byte(ref+"\n"))

	want := hookLine(t, `<active-reference kit="demo" path=`+strconv.Quote(ref)+
		">\nGUIDE <body> & more\n</active-reference>\n")
	r := sessionStartReferences(t, home, env, compactPayload)
	if r.code != exitOK || r.stdout != want || r.stderr != "" {
		t.Fatalf("compact = %+v\nwant stdout %q", r, want)
	}

	writeFile(t, filepath.Join(home, ".config", "stack", "config.toml"), []byte("version = \n"))
	if r := sessionStartReferences(t, home, env, compactPayload); r.code != exitOK ||
		r.stdout != want || r.stderr != "" {
		t.Fatalf("compact with broken config = %+v", r)
	}
	if r := sessionStartReferences(t, home, map[string]string{"STACK_DEBUG": "1"},
		compactPayload); r.stdout != want || !strings.Contains(r.stderr, "using defaults") {
		t.Fatalf("compact with broken config and STACK_DEBUG=1 = %+v", r)
	}

	for _, payload := range []string{"x", "", "[]", `{"session_id":1}`} {
		if r := sessionStartReferences(t, home, env, payload); r.code != exitOK ||
			r.stdout != "" || r.stderr != "" {
			t.Errorf("payload %q = %+v, want exit 0 and no output", payload, r)
		}
	}
}

// L13: a `.kits` lock not taken in 1 s, or a `.kits` that cannot be read, prints its marker.
func TestSessionStartReferencesKits(t *testing.T) {
	t.Run("locked", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(paths.SessionsDir(home), 0o700); err != nil {
			t.Fatal(err)
		}
		holdKitsLock(t, home, "s1")
		for _, debug := range []string{"", "1"} {
			r := sessionStartReferences(t, home, map[string]string{"STACK_DEBUG": debug},
				compactPayload)
			want := hookLine(t, "[active references omitted: .kits locked]\n")
			if r.code != exitOK || r.stdout != want || r.stderr != "" {
				t.Errorf("STACK_DEBUG=%q: %+v, want stdout %q and no stderr", debug, r, want)
			}
		}
	})

	t.Run("unreadable", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(paths.SessionKitsFile(home, "s1"), 0o700); err != nil {
			t.Fatal(err)
		}
		want := hookLine(t, "[active references omitted: .kits unreadable]\n")
		r := sessionStartReferences(t, home, nil, compactPayload)
		if r.code != exitOK || r.stdout != want || r.stderr != "" {
			t.Errorf("without debug: %+v, want stdout %q and no stderr", r, want)
		}
		r = sessionStartReferences(t, home, map[string]string{"STACK_DEBUG": "1"}, compactPayload)
		if r.code != exitOK || r.stdout != want || !strings.Contains(r.stderr, "s1.kits") {
			t.Errorf("STACK_DEBUG=1: %+v, want stdout %q and the diagnostic", r, want)
		}
	})
}

// Guard: `kit open` prints the same with and without a declaration.
func TestKitOpenIgnoresDeclaration(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"STACK_SESSION_ID": "s1"}
	kitDir := filepath.Join(home, ".local", "state", "stack", "kits", "demo")
	writeFile(t, filepath.Join(kitDir, "state.md"), []byte("STATE\n"))
	before := runIn(t, home, env, "kit", "open", "demo")
	ref := filepath.Join(t.TempDir(), "guide.md")
	writeFile(t, ref, []byte("GUIDE\n"))
	writeFile(t, filepath.Join(kitDir, "active-references.txt"), []byte(ref+"\n"))
	after := runIn(t, home, env, "kit", "open", "demo")
	if before != after || before.code != exitOK || !strings.Contains(after.stdout, "STATE") {
		t.Fatalf("kit open before %+v, after %+v", before, after)
	}
}
