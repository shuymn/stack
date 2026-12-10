package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/shuymn/stack/internal/hookio"
	"github.com/shuymn/stack/internal/kit"
	"github.com/shuymn/stack/internal/paths"
)

const referenceTag = "active-reference"

// References runs `stack hook claude session-start-references`: on compact only, it restores the
// active references declared by the session's kits within Budget. It returns the hook stdout (nil
// for none) and the errors it swallowed. It never writes CLAUDE_ENV_FILE.
func References(ctx context.Context, p Params) ([]byte, []error) {
	return references(ctx, p, os.OpenRoot)
}

func references(
	ctx context.Context,
	p Params,
	openRoot func(string) (*os.Root, error),
) ([]byte, []error) {
	if p.Input.Source != sourceCompact || !paths.ValidSessionID(p.Input.SessionID) ||
		p.Home == "" {
		return nil, nil
	}
	pcs, err := referencePieces(ctx, p, openRoot)
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	a := newAllocator()
	for _, pc := range pcs {
		a.reserve(pc)
	}
	for _, pc := range pcs {
		a.place(pc, 0)
	}
	text := join(pcs)
	if text == "" {
		return nil, errs
	}
	out, err := hookio.Context(text)
	if err != nil {
		return nil, append(errs, err)
	}
	return out, errs
}

func referencePieces(
	ctx context.Context,
	p Params,
	openRoot func(string) (*os.Root, error),
) ([]*piece, error) {
	root, err := filepath.Abs(paths.FromConfig(p.Home, p.Config.Kit.Root))
	if err != nil {
		return nil, fmt.Errorf("kit root: %w", err)
	}
	refs, err := (kit.Store{Home: p.Home, Timeout: lockTimeout}).Refs(ctx, p.Input.SessionID, root)
	switch {
	case errors.Is(err, kit.ErrLocked):
		return []*piece{{body: "[active references omitted: .kits locked]"}}, nil
	case err != nil:
		return []*piece{{body: "[active references omitted: .kits unreadable]"}}, err
	}
	var pcs []*piece
	seen := map[string]bool{}
	for _, r := range refs {
		pcs = append(pcs, kitReferences(p.Home, r, seen, openRoot)...)
	}
	return pcs, nil
}

func kitReferences(
	home string,
	r kit.Ref,
	seen map[string]bool,
	openRoot func(string) (*os.Root, error),
) []*piece {
	root, err := openRoot(r.Dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return []*piece{{body: "[unreadable: " + r.Dir + "]"}}
	}
	defer func() { _ = root.Close() }()
	data, err := kit.ReadDeclaration(root)
	switch {
	case errors.Is(err, kit.ErrMissing):
		return nil
	case err != nil:
		return []*piece{{body: "[unreadable: " + filepath.Join(r.Dir, kit.ReferencesFile) + "]"}}
	}
	var pcs []*piece
	for _, ref := range kit.References(home, data, seen) {
		if ref.Marker != "" {
			pcs = append(pcs, &piece{body: ref.Marker})
			continue
		}
		head := "<" + referenceTag + " kit=" + strconv.Quote(r.Slug) +
			" path=" + strconv.Quote(ref.Path) + ">\n"
		pcs = append(pcs, &piece{
			head: head,
			tail: "\n</" + referenceTag + ">",
			body: ref.Body,
			kind: "active reference",
			path: ref.Path,
		})
	}
	return pcs
}
