package contract

import (
	"fmt"
	"go/ast"
	"go/parser"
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

const (
	architectureDoc = "docs/architecture.md"
	prefixHeading   = "## Design doc conventions"
	contractHeading = "## Contract checks"
)

var contractHeader = []string{"ID", "Claim (EARS)", "Tests"}

var (
	prefixRow    = regexp.MustCompile("^\\| `([A-Z]+)` \\| (.+) \\|$")
	prefixLink   = regexp.MustCompile(`\]\(([^)#]+)\)`)
	claimID      = regexp.MustCompile(`^([A-Z]+)-[0-9]+$`)
	separator    = regexp.MustCompile(`^:?-+:?$`)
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
	tables := map[string]int{}
	for _, doc := range mappedDocs(c.prefixes) {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(doc))); err == nil {
			tables[doc] = c.readTable(t, root, doc, report)
		}
	}
	for _, doc := range markdownDocs(t, root) {
		checkHeaders(t, root, doc, tables[doc], report)
	}
	if len(c.ids) == 0 {
		t.Fatal("no claim IDs found in any contract-check table")
	}

	funcs := map[string]map[string]bool{}
	for _, ref := range c.tests {
		checkTest(t, root, ref, funcs, report)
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

func readLines(t *testing.T, root, rel string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return lines
}

func checkHeaders(
	t *testing.T,
	root, doc string,
	table int,
	report func(location, string, ...any),
) {
	t.Helper()
	for i, line := range readLines(t, root, doc) {
		if isTableLine(line) && slices.Equal(splitRow(line), contractHeader) && table != i+1 {
			report(
				location{doc, i + 1},
				"contract-check header outside the %q table",
				contractHeading,
			)
		}
	}
}

func markdownDocs(t *testing.T, root string) []string {
	t.Helper()
	var docs []string
	err := fs.WalkDir(os.DirFS(root), ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && rel != "." && rel != "docs" && !strings.HasPrefix(rel, "docs/"):
			return fs.SkipDir
		case d.Type().IsRegular() && strings.HasSuffix(rel, ".md") &&
			(rel == "README.md" || strings.HasPrefix(rel, "docs/")):
			docs = append(docs, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func mappedDocs(prefixes map[string]string) []string {
	var docs []string
	for _, doc := range prefixes {
		if !slices.Contains(docs, doc) {
			docs = append(docs, doc)
		}
	}
	slices.Sort(docs)
	return docs
}

func readDir(t *testing.T, root, rel, suffix string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), suffix) {
			names = append(names, e.Name())
		}
	}
	return names
}

type tableRow struct {
	at   location
	line string
}

func isTableLine(line string) bool { return strings.HasPrefix(strings.TrimLeft(line, " \t"), "|") }

func firstTable(
	lines []string,
	rel, heading string,
	report func(location, string, ...any),
	header ...string,
) (int, []tableRow) {
	start := slices.Index(lines, heading)
	if start < 0 {
		report(location{rel, 1}, "no %q heading", heading)
		return 0, nil
	}
	i := start + 1
	for i < len(lines) && !isTableLine(lines[i]) && !strings.HasPrefix(lines[i], "#") {
		i++
	}
	if i == len(lines) || !isTableLine(lines[i]) {
		report(location{rel, start + 1}, "no table under %q", heading)
		return 0, nil
	}
	if !slices.Equal(splitRow(lines[i]), header) {
		report(location{rel, i + 1}, "the first table under %q is not %q", heading, header)
		return 0, nil
	}
	if i+1 == len(lines) || !isSeparator(lines[i+1], len(header)) {
		report(
			location{rel, i + 2},
			"table header is not followed by a %d-cell separator row",
			len(header),
		)
		return 0, nil
	}
	var rows []tableRow
	ended := false
	for j := i + 2; j < len(lines) && !strings.HasPrefix(lines[j], "#"); j++ {
		switch line := strings.TrimLeft(lines[j], " \t"); {
		case line == "":
			ended = true
		case len(lines[j])-len(line) >= 4 || strings.Contains(lines[j][:len(lines[j])-len(line)], "\t"):
			report(location{rel, j + 1}, "a line under %q is indented as code", heading)
		case isTableLine(line) && !ended:
			rows = append(rows, tableRow{at: location{rel, j + 1}, line: line})
		default:
			report(location{rel, j + 1}, "the %q section continues after its table", heading)
		}
	}
	return i + 1, rows
}

func isSeparator(line string, n int) bool {
	cells := splitRow(line)
	if len(cells) != n {
		return false
	}
	for _, cell := range cells {
		if !separator.MatchString(cell) {
			return false
		}
	}
	return true
}

func readPrefixes(
	t *testing.T,
	root string,
	report func(location, string, ...any),
) map[string]string {
	t.Helper()
	prefixes := map[string]string{}
	lines := readLines(t, root, architectureDoc)
	_, rows := firstTable(lines, architectureDoc, prefixHeading, report, "Prefix", "Doc")
	for _, row := range rows {
		at, line := row.at, row.line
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
	root, rel string,
	report func(location, string, ...any),
) int {
	t.Helper()
	header, rows := firstTable(
		readLines(t, root, rel),
		rel,
		contractHeading,
		report,
		contractHeader...)
	for _, row := range rows {
		at, line := row.at, row.line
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
	return header
}

func splitRow(line string) []string {
	var (
		cells []string
		cur   strings.Builder
		code  bool
	)
	body := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|")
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

func checkTest(
	t *testing.T,
	root string,
	ref testRef,
	funcs map[string]map[string]bool,
	report func(location, string, ...any),
) {
	t.Helper()
	if slices.Contains(strings.Split(ref.dir, "/"), "..") {
		report(ref.at, "%s.%s: the directory leaves the repository", ref.dir, ref.name)
		return
	}
	names, ok := funcs[ref.dir]
	if !ok {
		names = testFuncs(t, root, ref.dir)
		funcs[ref.dir] = names
	}
	switch {
	case names == nil:
		report(ref.at, "%s.%s: no directory %s", ref.dir, ref.name, ref.dir)
	case !names[ref.name]:
		report(ref.at, "%s.%s: no func %s in %s/*_test.go", ref.dir, ref.name, ref.name, ref.dir)
	}
}

func testFuncs(t *testing.T, root, dir string) map[string]bool {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(dir))
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return nil
	}
	names := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range readDir(t, root, dir, "_test.go") {
		f, err := parser.ParseFile(
			fset, filepath.Join(path, name), nil, parser.SkipObjectResolution,
		)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
				names[fn.Name.Name] = true
			}
		}
	}
	return names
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
		if !d.Type().IsRegular() || !strings.HasSuffix(rel, ".go") {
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
