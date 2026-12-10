package kit

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func notAbsolute(line string) Reference {
	return Reference{Marker: "[active reference skipped: not absolute: " + line + "]"}
}

func TestReferenceLines(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	abs := func(name string) string { return filepath.Join(base, name) }

	declaration := "\uFEFF" + abs("first.md") + "\r\n" +
		abs("second.md") + " \n" +
		"\n  \n\r\n" +
		"rel/x.md\n" +
		"~other/x.md\n" +
		"~/h.md\n" +
		"~\n" +
		"\xff" + abs("bad.md") + "\n" +
		abs("after.md")

	want := []Reference{
		{Path: abs("first.md")},
		{Path: abs("second.md")},
		notAbsolute("rel/x.md"),
		notAbsolute("~other/x.md"),
		{Path: filepath.Join(home, "h.md")},
		{Path: home},
		{Marker: "[active reference skipped: invalid UTF-8: \uFFFD" + abs("bad.md") + "]"},
		{Path: abs("after.md")},
	}
	if got := referenceLines(home, []byte(declaration)); !slices.Equal(got, want) {
		t.Fatalf("referenceLines =\n%q\nwant\n%q", got, want)
	}

	twoBOMs := referenceLines(home, []byte("\uFEFF\uFEFF"+abs("first.md")+"\n"))
	if want := []Reference{notAbsolute("\uFEFF" + abs("first.md"))}; !slices.Equal(twoBOMs, want) {
		t.Errorf("two leading BOMs: referenceLines = %q, want %q", twoBOMs, want)
	}

	for _, h := range []string{"", "relative-home"} {
		got := referenceLines(h, []byte("~/h.md\n~\n"))
		want := []Reference{notAbsolute("~/h.md"), notAbsolute("~")}
		if !slices.Equal(got, want) {
			t.Errorf("home %q: referenceLines = %q, want %q", h, got, want)
		}
	}
}

func TestReferenceSkips(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.md")
	write(t, valid, "VALID\n")
	directory := filepath.Join(dir, "sub")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "big.md")
	write(t, big, strings.Repeat("b", fileLimit+1))
	limit := filepath.Join(dir, "limit.md")
	write(t, limit, strings.Repeat("l", fileLimit))

	type skipCase struct {
		name, path, marker string
	}
	cases := []skipCase{
		{"missing", filepath.Join(dir, "none.md"), "missing"},
		{"directory", directory, "not a regular file"},
		{"over 1 MiB by Stat", big, "over 1 MiB"},
	}
	if runtime.GOOS != "windows" {
		// A stat error other than not-exist: a path below a regular file is ENOTDIR on POSIX, while
		// Windows reports it as not found.
		cases = append(cases,
			skipCase{"stat error", filepath.Join(valid, "x.md"), "unreadable"})
		if os.Geteuid() != 0 {
			locked := filepath.Join(dir, "locked.md")
			write(t, locked, "LOCKED")
			if err := os.Chmod(locked, 0); err != nil {
				t.Fatal(err)
			}
			cases = append(cases, skipCase{"open error", locked, "unreadable"})
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := References("", []byte(c.path+"\n"+valid+"\n"), map[string]bool{})
			want := []Reference{
				{Marker: "[active reference skipped: " + c.marker + ": " + c.path + "]"},
				{Path: valid, Body: "VALID"},
			}
			if !slices.Equal(got, want) {
				t.Fatalf("References = %q, want %q", got, want)
			}
		})
	}

	t.Run("exactly 1 MiB", func(t *testing.T) {
		t.Parallel()
		got := References("", []byte(limit), map[string]bool{})
		want := []Reference{{Path: limit, Body: strings.Repeat("l", fileLimit)}}
		if !slices.Equal(got, want) {
			t.Fatalf("References of a 1 MiB file: %d refs, want one whole body", len(got))
		}
	})
}

func TestReferenceSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "target.md")
	write(t, target, "TARGET\r\nBODY\n")
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got := References("", []byte(link), map[string]bool{})
	want := []Reference{{Path: link, Body: "TARGET\nBODY"}}
	if !slices.Equal(got, want) {
		t.Fatalf("References = %q, want %q", got, want)
	}
}

func TestReferencesSeen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	write(t, a, "A")
	seen := map[string]bool{a: true}
	got := References("", []byte(a+"\n"+filepath.Join(dir, "b.md")+"\n"+a), seen)
	want := []Reference{
		{Marker: "[active reference skipped: missing: " + filepath.Join(dir, "b.md") + "]"},
	}
	if !slices.Equal(got, want) || !seen[filepath.Join(dir, "b.md")] {
		t.Fatalf("References = %q, seen %v; want %q", got, seen, want)
	}
}
