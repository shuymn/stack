package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sessionStart pipes payload into `stack hook claude <sub>` with home and env.
func sessionStart(t *testing.T, sub, home string, env map[string]string, payload string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"hook", "claude", sub}, Env{
		Stdin:  strings.NewReader(payload),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(k string) string { return env[k] },
		Home:   home,
	})
	return result{code, stdout.String(), stderr.String()}
}

func TestSessionStart(t *testing.T) {
	home := t.TempDir()
	envFile := filepath.Join(t.TempDir(), "env")
	env := map[string]string{"STACK_SESSION_ID": "s1", "CLAUDE_ENV_FILE": envFile}
	if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK {
		t.Fatalf("kit open = %+v", r)
	}
	statePath := filepath.Join(home, ".local", "state", "stack", "kits", "demo", "state.md")
	writeFile(t, statePath, []byte("DEMO STATE\n"))

	r := sessionStart(t, "session-start", home, env, `{"session_id":"s1","source":"startup"}`)
	if r.code != exitOK || r.stdout != "" || r.stderr != "" {
		t.Fatalf("startup = %+v", r)
	}
	data, err := os.ReadFile(envFile)
	if err != nil || string(data) != "export STACK_SESSION_ID='s1'\n" {
		t.Fatalf("env file = %q, %v", data, err)
	}

	r = sessionStart(t, "session-start", home, env, `{"session_id":"s1","source":"compact"}`)
	var out struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if r.code != exitOK || json.Unmarshal([]byte(r.stdout), &out) != nil ||
		out.HookSpecificOutput.HookEventName != "SessionStart" ||
		!strings.Contains(out.HookSpecificOutput.AdditionalContext, "DEMO STATE") {
		t.Fatalf("compact = %+v", r)
	}

	// A broken config falls back to the defaults: the default agent type still marks a worker.
	writeFile(t, filepath.Join(home, ".config", "stack", "config.toml"), []byte("version = \n"))
	writeFile(t, filepath.Join(home, ".claude", "agents", "opus-worker.md"), []byte("RULES\n"))
	r = sessionStart(
		t,
		"session-start",
		home,
		nil,
		`{"session_id":"s2","source":"compact","agent_type":"opus-worker"}`,
	)
	if r.code != exitOK || !strings.Contains(r.stdout, "RULES") || r.stderr != "" {
		t.Fatalf("compact with broken config = %+v", r)
	}

	for _, payload := range []string{"x", "", "[]", `{"session_id":1}`} {
		if r := sessionStart(
			t,
			"session-start",
			home,
			env,
			payload,
		); r.code != exitOK ||
			r.stdout != "" ||
			r.stderr != "" {
			t.Errorf("payload %q = %+v, want exit 0 and no output", payload, r)
		}
	}
}

// TestSessionStartItems covers W5 of docs/design/kit-contracts.md §4: compaction restores a kit
// whose items file `kit open` warns about without any item diagnostic, with and without
// STACK_DEBUG.
func TestSessionStartItems(t *testing.T) {
	for _, content := range []string{
		`null`,
		`{"items": [null, {"role": "all", "rule": "kept"}]}`,
		`{"items": [{"role": "all", "rule": "kept"}, 1e400]}`,
	} {
		for _, debug := range []string{"", "1"} {
			t.Run(content+" STACK_DEBUG="+debug, func(t *testing.T) {
				home := t.TempDir()
				env := map[string]string{"STACK_SESSION_ID": "s1", "STACK_DEBUG": debug}
				kitDir := filepath.Join(home, ".local", "state", "stack", "kits", "demo")
				writeFile(t, filepath.Join(kitDir, "state.md"), []byte("DEMO STATE\n"))
				writeFile(t, filepath.Join(kitDir, "attention", "items.json"), []byte(content))
				if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK ||
					!strings.Contains(r.stderr, "attention items ignored") {
					t.Fatalf("kit open = %+v, want its warning", r)
				}

				r := sessionStart(
					t,
					"session-start",
					home,
					env,
					`{"session_id":"s1","source":"compact"}`,
				)
				var out struct {
					HookSpecificOutput struct {
						AdditionalContext string `json:"additionalContext"`
					} `json:"hookSpecificOutput"`
				}
				if r.code != exitOK || json.Unmarshal([]byte(r.stdout), &out) != nil {
					t.Fatalf("compact = %+v", r)
				}
				restored := out.HookSpecificOutput.AdditionalContext
				if !strings.Contains(restored, "DEMO STATE") ||
					strings.Contains(content, "kept") != strings.Contains(restored, "- kept") {
					t.Fatalf("compact restored %q", restored)
				}
				for _, s := range []string{r.stderr, restored} {
					if strings.Contains(s, "ignored") || strings.Contains(s, "items.json:") {
						t.Fatalf("compact wrote an item diagnostic: stderr %q, context %q",
							r.stderr, restored)
					}
				}
			})
		}
	}
}

// A relative `[kit] root` names one dir, under the config file's dir, whatever the working dir.
func TestRelativeKitRoot(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "stack", "config.toml"),
		[]byte("[kit]\nroot = \"kits\"\n"))
	env := map[string]string{"STACK_SESSION_ID": "s1"}
	opened := t.TempDir()
	t.Chdir(opened)
	if r := runIn(t, home, env, "kit", "open", "demo"); r.code != exitOK {
		t.Fatalf("kit open = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(opened, "kits")); !os.IsNotExist(err) {
		t.Fatalf("kit dir created under the working dir: %v", err)
	}
	writeFile(t, filepath.Join(home, ".config", "stack", "kits", "demo", "state.md"),
		[]byte("DEMO STATE\n"))
	t.Chdir(t.TempDir())
	r := sessionStart(t, "session-start", home, nil, `{"session_id":"s1","source":"compact"}`)
	if !strings.Contains(r.stdout, "DEMO STATE") {
		t.Fatalf("compact from another dir = %+v", r)
	}
}
