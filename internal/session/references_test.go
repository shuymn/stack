package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/shuymn/stack/internal/hookio"
)

const declName = "active-references.txt"

func (f *fixture) references(
	in hookio.Input,
	openRoot func(string) (*os.Root, error),
) (string, []error) {
	f.t.Helper()
	if openRoot == nil {
		openRoot = os.OpenRoot
	}
	p := Params{
		Input:  in,
		Home:   f.home,
		Getenv: func(k string) string { return f.env[k] },
		Config: f.cfg,
	}
	out, errs := references(f.t.Context(), p, openRoot)
	if out == nil {
		return "", errs
	}
	var doc struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		f.t.Fatalf("hook output %q: %v", out, err)
	}
	if doc.HookSpecificOutput.HookEventName != "SessionStart" {
		f.t.Fatalf("hook output %q: wrong event", out)
	}
	ctx := doc.HookSpecificOutput.AdditionalContext
	if n := units(ctx); n > contractLimit {
		f.t.Fatalf("context is %d UTF-16 units, over %d", n, contractLimit)
	}
	return ctx, errs
}

const (
	refTail = "\n</active-reference>"
	finalLF = 1
)

func refBlock(slug, path, body string) string {
	return "<active-reference kit=" + strconv.Quote(slug) + " path=" + strconv.Quote(path) +
		">\n" + body + refTail
}

func (f *fixture) declare(slug string, lines ...string) {
	f.t.Helper()
	f.open(slug, map[string]string{declName: strings.Join(lines, "\n") + "\n"})
}

func omittedRef(path string) string {
	return "[active reference omitted: context limit: " + path + "]"
}

func TestReferencesCompact(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	write(t, a, "---\nname: a\n---\r\nline one\r\nline two")
	b := filepath.Join(dir, "b.md")
	write(t, b, "  b \xff body\n\n")
	c := filepath.Join(dir, "c.md")
	write(t, c, "C\n")
	f.declare("one", a, c)
	f.declare("two", b)

	got, errs := f.references(compactIn(testID), nil)
	want := refBlock("one", a, "---\nname: a\n---\nline one\nline two") + "\n\n" +
		refBlock("one", c, "C") + "\n\n" +
		refBlock("two", b, "b \uFFFD body") + "\n"
	if got != want || errs != nil {
		t.Fatalf("references = %q, %v\nwant %q", got, errs, want)
	}
}

func TestReferencesDedupe(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	dir := t.TempDir()
	g := filepath.Join(dir, "g.md")
	write(t, g, "G")
	if err := os.Mkdir(filepath.Join(dir, "link"), 0o700); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	viaLink := dir + sep + "link" + sep + ".." + sep + "g.md"
	f.declare("one", g, viaLink, g)
	f.declare("two", g)

	got, _ := f.references(compactIn(testID), nil)
	want := refBlock("one", g, "G") + "\n\n" + refBlock("one", viaLink, "G") + "\n"
	if got != want {
		t.Fatalf("references = %q\nwant %q", got, want)
	}
}

func TestReferencesDeclarationFile(t *testing.T) {
	t.Parallel()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	ref := filepath.Join(t.TempDir(), "ref.md")
	write(t, ref, "REF")
	write(t, outside, ref+"\n")

	cases := []struct {
		name   string
		make   func(t *testing.T, decl string)
		marked bool
	}{
		{"directory", func(t *testing.T, decl string) {
			t.Helper()
			if err := os.Mkdir(decl, 0o700); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"dangling symlink", func(t *testing.T, decl string) {
			t.Helper()
			if err := os.Symlink("nowhere.txt", decl); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}, true},
		{"symlink leaving the kit", func(t *testing.T, decl string) {
			t.Helper()
			if err := os.Symlink(outside, decl); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}, true},
		{"over 1 MiB", func(t *testing.T, decl string) {
			t.Helper()
			write(t, decl, ref+"\n"+strings.Repeat(" ", 1<<20))
		}, true},
		{"absent", func(*testing.T, string) {}, false},
		{"blank", func(t *testing.T, decl string) {
			t.Helper()
			write(t, decl, "\uFEFF\n  \r\n\n")
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.open("demo", nil)
			decl := filepath.Join(f.kitDir("demo"), declName)
			c.make(t, decl)
			got, errs := f.references(compactIn(testID), nil)
			want := ""
			if c.marked {
				want = "[unreadable: " + decl + "]\n"
			}
			if got != want || errs != nil {
				t.Fatalf("references = %q, %v; want %q", got, errs, want)
			}
		})
	}
}

func TestReferencesBudget(t *testing.T) {
	t.Parallel()

	t.Run("cut inside a surrogate pair", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		path := filepath.Join(t.TempDir(), "emoji.md")
		head := "<active-reference kit=\"demo\" path=" + strconv.Quote(path) + ">\n"
		const emoji, halfEmoji = 1000, 1
		cut := "\n[...cut 2000 chars]"
		as := contractLimit - units(head) - units(refTail) - finalLF - len(cut) - halfEmoji
		write(t, path, strings.Repeat("a", as)+strings.Repeat("\U0001F600", emoji))
		f.declare("demo", path)

		got, _ := f.references(compactIn(testID), nil)
		want := head + strings.Repeat("a", as) + cut + refTail + "\n"
		if got != want {
			t.Fatalf("references = %q\nwant %q", squash(got), squash(want))
		}
		if units(got) != contractLimit-1 {
			t.Fatalf("units = %d", units(got))
		}
	})

	t.Run("ascii cut keeps every unit that fits", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		path := filepath.Join(t.TempDir(), "long.md")
		const size = 20000
		write(t, path, strings.Repeat("a", size))
		f.declare("demo", path)
		head := "<active-reference kit=\"demo\" path=" + strconv.Quote(path) + ">\n"
		fiveDigitCut := len("\n[...cut 10000 chars]")
		kept := contractLimit - units(head) - units(refTail) - finalLF - fiveDigitCut

		got, _ := f.references(compactIn(testID), nil)
		want := head + strings.Repeat("a", kept) +
			fmt.Sprintf("\n[...cut %d chars]", size-kept) + refTail + "\n"
		if got != want || units(got) != contractLimit {
			t.Fatalf("references = %q (%d units)\nwant %q", squash(got), units(got), squash(want))
		}
	})

	t.Run("an oversized first file leaves the next one its omitted marker", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		dir := t.TempDir()
		big := filepath.Join(dir, "big.md")
		write(t, big, strings.Repeat("b", 20000))
		small := filepath.Join(dir, "small.md")
		write(t, small, "small")
		f.declare("demo", big, small)

		got, _ := f.references(compactIn(testID), nil)
		head := "<active-reference kit=\"demo\" path=" + strconv.Quote(big) + ">\n"
		if !strings.HasPrefix(got, head+"bbb") ||
			!strings.HasSuffix(got, " chars]\n</active-reference>\n\n"+omittedRef(small)+"\n") {
			t.Fatalf("references = %q", squash(got))
		}
	})

	t.Run("a marker too long to fit leaves room for a shorter one", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		long := strings.Repeat("x", contractLimit)
		f.declare("demo", long, "short.md")
		got, _ := f.references(compactIn(testID), nil)
		if want := "[active reference skipped: not absolute: short.md]\n"; got != want {
			t.Fatalf("references = %q, want %q", squash(got), want)
		}
	})

	t.Run("skip markers leave a readable reference only its omitted marker", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		path := filepath.Join(t.TempDir(), "r.md")
		write(t, path, strings.Repeat("R", 100))
		omitted := omittedRef(path)
		// The omitted marker, a blank line, one skip marker filling the rest, the final LF.
		skipPrefix := "[active reference skipped: not absolute: "
		const blankLine, closing = 2, 1
		line := strings.Repeat("y",
			contractLimit-units(omitted)-blankLine-len(skipPrefix)-closing-finalLF)
		f.declare("demo", path, line)

		got, _ := f.references(compactIn(testID), nil)
		want := omitted + "\n\n" + skipPrefix + line + "]\n"
		if got != want {
			t.Fatalf("references = %q\nwant %q", squash(got), squash(want))
		}
		if units(got) != contractLimit {
			t.Fatalf("units = %d", units(got))
		}
	})
}

func TestReferencesQuiet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	envFile := filepath.Join(t.TempDir(), "env")
	const envContent = "export OTHER=1\n"
	write(t, envFile, envContent)
	f.env[EnvFile] = envFile
	ref := filepath.Join(t.TempDir(), "ref.md")
	write(t, ref, "REF")
	f.declare("demo", ref)

	checkEnv := func() {
		t.Helper()
		data, err := os.ReadFile(envFile)
		if err != nil || string(data) != envContent {
			t.Fatalf("env file = %q, %v; want it unchanged", data, err)
		}
	}
	for _, source := range []string{"startup", "resume", "clear", "fork", "future", ""} {
		in := hookio.Input{SessionID: testID, Source: source}
		if got, errs := f.references(in, nil); got != "" || errs != nil {
			t.Errorf("source %q: references = %q, %v; want nothing", source, got, errs)
		}
		checkEnv()
	}
	if got, _ := f.references(compactIn(testID), nil); got != refBlock("demo", ref, "REF")+"\n" {
		t.Fatalf("compact = %q", got)
	}
	checkEnv()

	for _, in := range []hookio.Input{compactIn("other"), compactIn("bad id")} {
		if got, errs := f.references(in, nil); got != "" || errs != nil {
			t.Errorf("session %q: references = %q, %v; want nothing", in.SessionID, got, errs)
		}
	}
	f.close("demo")
	f.open("plain", map[string]string{"state.md": "STATE"})
	f.open("empty", map[string]string{declName: "\n \n"})
	if got, errs := f.references(compactIn(testID), nil); got != "" || errs != nil {
		t.Fatalf("no non-empty declaration: references = %q, %v", got, errs)
	}
	checkEnv()
}

func TestReferencesVanishedKit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ref := filepath.Join(t.TempDir(), "ref.md")
	write(t, ref, "REF")
	f.declare("gone", ref)
	f.declare("kept", ref)
	gone := f.kitDir("gone")

	vanish := func(dir string) (*os.Root, error) {
		if dir == gone {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		}
		return os.OpenRoot(dir)
	}
	got, errs := f.references(compactIn(testID), vanish)
	if want := refBlock("kept", ref, "REF") + "\n"; got != want || errs != nil {
		t.Fatalf("references = %q, %v; want %q", got, errs, want)
	}

	f.declare("gone", ref)
	failing := func(dir string) (*os.Root, error) {
		if dir == gone {
			return nil, errors.New("permission denied")
		}
		return os.OpenRoot(dir)
	}
	got, _ = f.references(compactIn(testID), failing)
	want := "[unreadable: " + gone + "]\n\n" + refBlock("kept", ref, "REF") + "\n"
	if got != want {
		t.Fatalf("references = %q; want %q", got, want)
	}
}

func TestCompactIgnoresDeclaration(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ref := filepath.Join(t.TempDir(), "ref.md")
	write(t, ref, "REF")
	f.open("demo", map[string]string{"state.md": "STATE", "NORTH.md": "NORTH"})
	before, berrs := f.start(compactIn(testID))
	write(t, filepath.Join(f.kitDir("demo"), declName), ref+"\n")
	after, aerrs := f.start(compactIn(testID))
	if before != after || berrs != nil || aerrs != nil || !strings.Contains(after, "STATE") {
		t.Fatalf("compact before %q (%v), after %q (%v)", before, berrs, after, aerrs)
	}
}
