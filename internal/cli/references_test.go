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

const refsHook = "session-start-references"

const compactPayload = `{"session_id":"s1","source":"compact"}`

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
	r := sessionStart(t, refsHook, home, env, compactPayload)
	if r.code != exitOK || r.stdout != want || r.stderr != "" {
		t.Fatalf("compact = %+v\nwant stdout %q", r, want)
	}

	writeFile(t, filepath.Join(home, ".config", "stack", "config.toml"), []byte("version = \n"))
	if r := sessionStart(t, refsHook, home, env, compactPayload); r.code != exitOK ||
		r.stdout != want || r.stderr != "" {
		t.Fatalf("compact with broken config = %+v", r)
	}
	if r := sessionStart(t, refsHook, home, map[string]string{"STACK_DEBUG": "1"},
		compactPayload); r.stdout != want || !strings.Contains(r.stderr, "using defaults") {
		t.Fatalf("compact with broken config and STACK_DEBUG=1 = %+v", r)
	}

	for _, payload := range []string{"x", "", "[]", `{"session_id":1}`} {
		if r := sessionStart(t, refsHook, home, env, payload); r.code != exitOK ||
			r.stdout != "" || r.stderr != "" {
			t.Errorf("payload %q = %+v, want exit 0 and no output", payload, r)
		}
	}
}

func TestSessionStartReferencesKits(t *testing.T) {
	t.Run("locked", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(paths.SessionsDir(home), 0o700); err != nil {
			t.Fatal(err)
		}
		holdKitsLock(t, home, "s1")
		for _, debug := range []string{"", "1"} {
			r := sessionStart(t, refsHook, home, map[string]string{"STACK_DEBUG": debug},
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
		r := sessionStart(t, refsHook, home, nil, compactPayload)
		if r.code != exitOK || r.stdout != want || r.stderr != "" {
			t.Errorf("without debug: %+v, want stdout %q and no stderr", r, want)
		}
		r = sessionStart(t, refsHook, home, map[string]string{"STACK_DEBUG": "1"}, compactPayload)
		if r.code != exitOK || r.stdout != want || !strings.Contains(r.stderr, "s1.kits") {
			t.Errorf("STACK_DEBUG=1: %+v, want stdout %q and the diagnostic", r, want)
		}
	})
}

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

func TestSessionStartReferencesKitRoot(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "stack", "config.toml"),
		[]byte("[kit]\nroot = \"custom-kits\"\n"))
	env := map[string]string{"STACK_SESSION_ID": "s1"}
	if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK {
		t.Fatalf("kit open = %+v", r)
	}
	ref := filepath.Join(t.TempDir(), "guide.md")
	writeFile(t, ref, []byte("GUIDE\n"))
	kitDir := filepath.Join(home, ".config", "stack", "custom-kits", "demo")
	writeFile(t, filepath.Join(kitDir, "active-references.txt"), []byte(ref+"\n"))

	want := hookLine(t, `<active-reference kit="demo" path=`+strconv.Quote(ref)+
		">\nGUIDE\n</active-reference>\n")
	if r := sessionStart(t, refsHook, home, env, compactPayload); r.code != exitOK ||
		r.stdout != want || r.stderr != "" {
		t.Fatalf("compact = %+v\nwant stdout %q", r, want)
	}
}

func TestSessionStartHooksWithDeclaration(t *testing.T) {
	home := t.TempDir()
	envFile := filepath.Join(t.TempDir(), "env")
	env := map[string]string{"STACK_SESSION_ID": "s1", "CLAUDE_ENV_FILE": envFile}
	if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK {
		t.Fatalf("kit open = %+v", r)
	}
	kitDir := filepath.Join(home, ".local", "state", "stack", "kits", "demo")
	writeFile(t, filepath.Join(kitDir, "state.md"), []byte("STATE\n"))
	const envBefore = "export OTHER=1\n"
	firstHook := func() (result, string) {
		t.Helper()
		writeFile(t, envFile, []byte(envBefore))
		r := sessionStart(t, "session-start", home, env, compactPayload)
		data, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatal(err)
		}
		return r, string(data)
	}
	without, envWithout := firstHook()
	if without.code != exitOK || without.stderr != "" ||
		!strings.Contains(without.stdout, "STATE") ||
		envWithout != envBefore+"export STACK_SESSION_ID='s1'\n" {
		t.Fatalf("first hook without a declaration = %+v, env %q", without, envWithout)
	}

	ref := filepath.Join(t.TempDir(), "guide.md")
	writeFile(t, ref, []byte("GUIDE\n"))
	writeFile(t, filepath.Join(kitDir, "active-references.txt"), []byte("rel.md\n"+ref+"\n"))
	with, envWith := firstHook()
	if with != without || envWith != envWithout {
		t.Fatalf("first hook with a declaration = %+v, env %q\nwant %+v, env %q",
			with, envWith, without, envWithout)
	}

	writeFile(t, envFile, []byte(envBefore))
	second := sessionStart(t, refsHook, home, env, compactPayload)
	want := hookLine(t, "[active reference skipped: not absolute: rel.md]\n\n"+
		`<active-reference kit="demo" path=`+strconv.Quote(ref)+">\nGUIDE\n</active-reference>\n")
	data, err := os.ReadFile(envFile)
	if second != (result{exitOK, want, ""}) || err != nil || string(data) != envBefore {
		t.Fatalf("second hook = %+v, env %q, %v\nwant stdout %q", second, data, err, want)
	}
}
