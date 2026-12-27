package app_test

import (
	"bufio"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
)

// publishedKinds are the change types the product publishes. The literal ones
// in store.Change are checked against this list by TestChangeKindsAreListed;
// the others are passed on by variables, such as the kind of a channel.
var publishedKinds = []string{
	"artist", "channel", "collection", "import", "job", "media", "metadata", "mcp_call", "playback", "program",
	"provider", "schedule", "settings", "storage", "token_limit", "track", "user", "watchlist", "webhook",
}

// unregistered are published kinds that no module registers, with the reason
// no open stream needs them.
var unregistered = map[string]string{
	"import": "the import command writes it once, and no interface listens for it",
}

// TestChangeKindsAreListed fails when code publishes a change type that is not
// in publishedKinds, so that TestPublishedKindsAreRegistered sees it.
func TestChangeKindsAreListed(t *testing.T) {
	found := literalKinds(t)
	if len(found) < 10 {
		t.Fatalf("found %d literal kinds: the scan is not reading the code", len(found))
	}
	for kind := range found {
		if !slices.Contains(publishedKinds, kind) {
			t.Errorf("%s is published but not listed in publishedKinds", kind)
		}
	}
}

// literalKinds returns the Kind values written as text in store.Change literals
// of the code, outside tests.
func literalKinds(t *testing.T) map[string]bool {
	t.Helper()
	fset, found := token.NewFileSet(), map[string]bool{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != "../.." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "web" || d.Name() == "docs" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		inStore := f.Name.Name == "store"
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isChange(lit.Type, inStore) {
				return true
			}
			for _, el := range lit.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "Kind" {
					continue
				}
				if bl, ok := kv.Value.(*ast.BasicLit); ok && bl.Kind == token.STRING {
					if v, err := strconv.Unquote(bl.Value); err == nil {
						found[v] = true
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// isChange reports whether a composite literal's type is store.Change, or Change
// inside package store.
func isChange(typ ast.Expr, inStore bool) bool {
	switch x := typ.(type) {
	case *ast.SelectorExpr:
		pkg, ok := x.X.(*ast.Ident)
		return ok && pkg.Name == "store" && x.Sel.Name == "Change"
	case *ast.Ident:
		return inStore && x.Name == "Change"
	}
	return false
}

// streamedTypes sends the types of the changes a live stream carries until it
// closes.
func streamedTypes(t *testing.T, c *apptest.Client) <-chan string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	res := c.Do(ctx, "GET", "/api/v1/changes?live=1", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("change stream: %s", res.Status)
	}
	out := make(chan string, 100)
	go func() {
		defer close(out)
		defer func() { _ = res.Body.Close() }()
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var change struct {
				Type string `json:"type"`
			}
			if json.Unmarshal([]byte(data), &change) == nil && change.Type != "" {
				out <- change.Type
			}
		}
	}()
	return out
}

// TestPublishedKindsAreRegistered announces every published kind to an open
// administrator's stream. A kind that no module registers never arrives, and
// one that is in unregistered must not arrive.
func TestPublishedKindsAreRegistered(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	types := streamedTypes(t, admin)
	var entries [][2]string
	for _, kind := range publishedKinds {
		entries = append(entries, [2]string{kind, "1"})
	}
	must(t, announce(s, entries...))

	got := map[string]bool{}
	want := len(publishedKinds) - len(unregistered)
	deadline := time.After(soon)
	for len(got) < want {
		select {
		case kind, open := <-types:
			if !open {
				t.Fatal("the change stream closed")
			}
			got[kind] = true
		case <-deadline:
			t.Fatalf("%d of %d registered kinds arrived: missing %v", len(got), want, missing(got))
		}
	}
	for _, kind := range publishedKinds {
		_, skipped := unregistered[kind]
		switch {
		case skipped && got[kind]:
			t.Errorf("%s arrives, so it is registered: remove it from unregistered", kind)
		case !skipped && !got[kind]:
			t.Errorf("%s is published but no module registers it", kind)
		}
	}
}

// missing lists the published kinds that have not arrived.
func missing(got map[string]bool) []string {
	var out []string
	for _, kind := range publishedKinds {
		if _, skipped := unregistered[kind]; !skipped && !got[kind] {
			out = append(out, kind)
		}
	}
	return out
}

// A viewer with a live stream gets the playback changes that music matching
// makes, so that an open Radio page shows new covers at once.
func TestViewerGetsPlayback(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	admin.Want(http.StatusCreated, "POST", "/api/v1/users", newUser("vera", "viewer"), nil)
	viewer := s.SignIn("vera", apptest.AdminPassword)
	types := streamedTypes(t, viewer)
	must(t, announce(s, [2]string{"playback", "track:1"}))
	select {
	case kind := <-types:
		if kind != "playback" {
			t.Fatalf("the viewer got %q, want playback", kind)
		}
	case <-time.After(soon):
		t.Fatal("the viewer did not get the playback change")
	}
}
