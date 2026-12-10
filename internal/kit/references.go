package kit

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/shuymn/stack/internal/paths"
)

// ReferencesFile is a kit's active-reference declaration, relative to the kit dir.
const ReferencesFile = "active-references.txt"

const fileLimit = 1 << 20

// Reference is one line of an active-reference declaration: a file read whole (Path and Body),
// or a bare skip Marker.
type Reference struct {
	Path   string
	Body   string
	Marker string
}

// ReadDeclaration returns the content of the kit's ReferencesFile under root, or ErrMissing when
// it does not exist. A declaration that is not a regular file or is over 1 MiB is an error, as is
// a symlink leaving the kit.
func ReadDeclaration(root *os.Root) ([]byte, error) {
	// A stat precedes the open: opening a FIFO blocks until a writer appears.
	info, err := Stat(root, ReferencesFile)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := root.Open(ReferencesFile)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ReferencesFile, err)
	}
	defer func() { _ = f.Close() }()
	return readRegular(f)
}

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = errors.New("over 1 MiB")
)

func readRegular(f *os.File) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", f.Name(), err)
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.Name(), err)
	}
	if len(data) > fileLimit {
		return nil, errTooLarge
	}
	return data, nil
}

// References turns a declaration into its references, in line order: each line resolved under
// home and read, or its skip marker. A resolved path already in seen is dropped; every path
// returned is added to seen.
func References(home string, declaration []byte, seen map[string]bool) []Reference {
	var out []Reference
	for _, line := range ReferenceLines(home, declaration) {
		if line.Marker != "" {
			out = append(out, line)
			continue
		}
		if seen[line.Path] {
			continue
		}
		seen[line.Path] = true
		out = append(out, ReadReference(line.Path))
	}
	return out
}

// ReferenceLines parses a declaration: one leading U+FEFF is dropped, each LF-separated line is
// trimmed, blank lines are skipped, and each other line becomes its resolved absolute Path or a
// skip Marker.
func ReferenceLines(home string, declaration []byte) []Reference {
	s := strings.TrimPrefix(string(declaration), "\uFEFF")
	var out []Reference
	for raw := range strings.SplitSeq(s, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			continue
		case !utf8.ValidString(line):
			shown := strings.ToValidUTF8(line, string(utf8.RuneError))
			out = append(out, skipped("invalid UTF-8", shown))
		default:
			if path, ok := resolve(home, line); ok {
				out = append(out, Reference{Path: path})
			} else {
				out = append(out, skipped("not absolute", line))
			}
		}
	}
	return out
}

func resolve(home, line string) (string, bool) {
	if home == "" && paths.TildeForm(line, true) {
		return "", false
	}
	path, ok := paths.Resolve(home, "", line, true)
	if !ok || path == "" || path == paths.ShellRoot || !filepath.IsAbs(path) {
		return "", false
	}
	return path, true
}

// ReadReference reads the file at path, which must be absolute, following symlinks: its rendered
// body, or a skip marker when it is missing, not a regular file, over 1 MiB or unreadable.
func ReadReference(path string) Reference {
	// A stat precedes the open: opening a FIFO blocks until a writer appears.
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return skipped("missing", path)
	case err != nil:
		return skipped("unreadable", path)
	case !info.Mode().IsRegular():
		return skipped(errNotRegular.Error(), path)
	case info.Size() > fileLimit:
		return skipped(errTooLarge.Error(), path)
	}
	f, err := os.Open(path)
	if err != nil {
		return skipped("unreadable", path)
	}
	defer func() { _ = f.Close() }()
	data, err := readRegular(f)
	switch {
	case errors.Is(err, errNotRegular), errors.Is(err, errTooLarge):
		return skipped(err.Error(), path)
	case err != nil:
		return skipped("unreadable", path)
	}
	return Reference{Path: path, Body: strings.ReplaceAll(text(data), "\r\n", "\n")}
}

func skipped(reason, subject string) Reference {
	return Reference{Marker: "[active reference skipped: " + reason + ": " + subject + "]"}
}
