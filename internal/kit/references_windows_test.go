package kit

import (
	"slices"
	"testing"
)

func TestReferenceLinesWindows(t *testing.T) {
	t.Parallel()
	declaration := "C:x\n" +
		`\x` + "\n" +
		"/\n" +
		"/c/..\n" +
		"/c/p/q.md\n" +
		`\\host\share\r.md` + "\n" +
		`D:\abs\y.md` + "\n" +
		`~\h.md` + "\n"
	want := []Reference{
		notAbsolute("C:x"),
		notAbsolute(`\x`),
		notAbsolute("/"),
		notAbsolute("/c/.."),
		{Path: `C:\p\q.md`},
		{Path: `\\host\share\r.md`},
		{Path: `D:\abs\y.md`},
		{Path: `C:\home\h.md`},
	}
	if got := referenceLines(`C:\home`, []byte(declaration)); !slices.Equal(got, want) {
		t.Fatalf("referenceLines =\n%q\nwant\n%q", got, want)
	}
}
