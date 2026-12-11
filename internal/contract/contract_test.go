package contract

import (
	"bufio"
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const architectureDoc = "docs/architecture.md"

var (
	prefixRow    = regexp.MustCompile("^\\| `([A-Z]+)` \\| (.+) \\|$")
	prefixLink   = regexp.MustCompile(`\]\(([^)#]+)\)`)
	claimID      = regexp.MustCompile(`^([A-Z]+)-[0-9]+$`)
	qualifiedRef = regexp.MustCompile(
		`^([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*)\.((?:Test|Fuzz|Benchmark|Example)[A-Za-z0-9_]*)$`,
	)
)

type location struct {
	file string
	line int
}

func (l location) String() string { return fmt.Sprintf("%s:%d", l.file, l.line) }

type testRef struct {
	at   location
	dir  string
	name string
}

type claims struct {
	ids      map[string]location
	prefixes map[string]string
	tests    []testRef
}

func TestContractTags(t *testing.T) {
	root := repoRoot(t)
	var problems []string
	report := func(at location, format string, args ...any) {
		problems = append(problems, at.String()+": "+fmt.Sprintf(format, args...))
	}

	c := claims{ids: map[string]location{}}
	c.prefixes = readPrefixes(t, root, report)
	docs, err := filepath.Glob(filepath.Join(root, "docs", "design", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	docs = append([]string{filepath.Join(root, filepath.FromSlash(architectureDoc))}, docs...)
	for _, doc := range docs {
		rel, err := filepath.Rel(root, doc)
		if err != nil {
			t.Fatal(err)
		}
		c.readTable(t, doc, filepath.ToSlash(rel), report)
	}
	if len(c.ids) == 0 {
		t.Fatal("no claim IDs found in any contract-check table")
	}

	for _, ref := range c.tests {
		checkTest(root, ref, report)
	}
	checkComments(t, root, c, report)
	t.Logf("%d claim IDs, %d test references", len(c.ids), len(c.tests))

	if len(problems) > 0 {
		t.Errorf("%d contract-tag problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the working directory")
		}
		dir = parent
	}
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		lines = append(lines, strings.TrimSuffix(sc.Text(), "\r"))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return lines
}

func readPrefixes(
	t *testing.T,
	root string,
	report func(location, string, ...any),
) map[string]string {
	t.Helper()
	prefixes := map[string]string{}
	lines := readLines(t, filepath.Join(root, filepath.FromSlash(architectureDoc)))
	in := false
	for i, line := range lines {
		at := location{architectureDoc, i + 1}
		switch {
		case line == "| Prefix | Doc |":
			in = true
			continue
		case !in:
			continue
		case !strings.HasPrefix(line, "|"):
			in = false
			continue
		case strings.HasPrefix(line, "|---"):
			continue
		}
		m := prefixRow.FindStringSubmatch(line)
		if m == nil {
			report(at, "unparsable prefix row %q", line)
			continue
		}
		doc := architectureDoc
		if link := prefixLink.FindStringSubmatch(m[2]); link != nil {
			doc = filepath.ToSlash(filepath.Join("docs", filepath.FromSlash(link[1])))
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(doc))); err != nil {
				report(at, "prefix %s maps to missing doc %s", m[1], doc)
			}
		} else if m[2] != "this page" {
			report(at, "prefix %s has no doc link", m[1])
		}
		if prev, ok := prefixes[m[1]]; ok {
			report(at, "prefix %s is listed twice (%s and %s)", m[1], prev, doc)
		}
		prefixes[m[1]] = doc
	}
	if len(prefixes) == 0 {
		t.Fatalf("%s: no prefix table found", architectureDoc)
	}
	return prefixes
}

func (c *claims) readTable(
	t *testing.T,
	path, rel string,
	report func(location, string, ...any),
) {
	t.Helper()
	in := false
	for i, line := range readLines(t, path) {
		at := location{rel, i + 1}
		switch {
		case strings.HasPrefix(line, "| ID | Claim (EARS) | Tests |"):
			in = true
			continue
		case !in:
			continue
		case !strings.HasPrefix(line, "|"):
			in = false
			continue
		case strings.HasPrefix(line, "|---"):
			continue
		}
		cells := splitRow(line)
		if len(cells) != 3 {
			report(at, "contract-check row has %d cells, want 3", len(cells))
			continue
		}
		id := cells[0]
		m := claimID.FindStringSubmatch(id)
		if m == nil {
			report(at, "malformed claim ID %q", id)
			continue
		}
		switch doc, ok := c.prefixes[m[1]]; {
		case !ok:
			report(at, "%s: prefix %s is not in the prefix table", id, m[1])
		case doc != rel:
			report(at, "%s: prefix %s belongs to %s", id, m[1], doc)
		}
		if prev, ok := c.ids[id]; ok {
			report(at, "%s is already defined at %s", id, prev)
		} else {
			c.ids[id] = at
		}
		for _, span := range codeSpans(cells[2]) {
			if r := qualifiedRef.FindStringSubmatch(span); r != nil {
				c.tests = append(c.tests, testRef{at: at, dir: r[1], name: r[2]})
			}
		}
	}
}

func splitRow(line string) []string {
	var (
		cells []string
		cur   strings.Builder
		code  bool
	)
	body := strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case ch == '\\' && i+1 < len(body) && body[i+1] == '|':
			cur.WriteString(`\|`)
			i++
		case ch == '`':
			code = !code
			cur.WriteByte(ch)
		case ch == '|' && !code:
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

func codeSpans(cell string) []string {
	var spans []string
	depth := 0
	for i := 0; i < len(cell); i++ {
		switch cell[i] {
		case '`':
			end := strings.IndexByte(cell[i+1:], '`')
			if end < 0 {
				return spans
			}
			if depth == 0 {
				spans = append(spans, cell[i+1:i+1+end])
			}
			i += end + 1
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
	}
	return spans
}

func checkTest(root string, ref testRef, report func(location, string, ...any)) {
	dir := filepath.Join(root, filepath.FromSlash(ref.dir))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		report(ref.at, "%s.%s: no directory %s", ref.dir, ref.name, ref.dir)
		return
	}
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		report(ref.at, "%s: %v", ref.dir, err)
		return
	}
	decl := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(ref.name) + `\(`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			report(ref.at, "%s: %v", f, err)
			return
		}
		if decl.Match(data) {
			return
		}
	}
	report(ref.at, "%s.%s: no func %s in %s/*_test.go", ref.dir, ref.name, ref.name, ref.dir)
}

func checkComments(t *testing.T, root string, c claims, report func(location, string, ...any)) {
	t.Helper()
	prefixes := make([]string, 0, len(c.prefixes))
	for p := range c.prefixes {
		prefixes = append(prefixes, p)
	}
	slices.Sort(prefixes)
	cite := regexp.MustCompile(`\b(?:` + strings.Join(prefixes, "|") + `)-[0-9]+\b`)

	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		src, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		fset := token.NewFileSet()
		file := fset.AddFile(rel, -1, len(src))
		var s scanner.Scanner
		s.Init(file, src, nil, scanner.ScanComments)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok != token.COMMENT {
				continue
			}
			line := fset.Position(pos).Line
			for _, loc := range cite.FindAllStringIndex(lit, -1) {
				id := lit[loc[0]:loc[1]]
				if _, ok := c.ids[id]; !ok {
					at := location{rel, line + strings.Count(lit[:loc[0]], "\n")}
					report(at, "comment cites %s, which no contract-check table defines", id)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
