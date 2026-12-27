package httpapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
)

// A compressing proxy rewrites the ETag and the browser sends that back. It
// must still match, and nothing else may.
func TestMatchesBehindCompressingProxy(t *testing.T) {
	cur := "current"
	tag := ETag(cur)
	hex := strings.Trim(tag, `"`)
	check := func(header string) error {
		return Matches[string](humakit.IfMatchInput{IfMatch: header})(cur)
	}
	for _, header := range []string{
		tag, "W/" + tag, `"other", W/` + tag, "*",
		`"` + hex + `-gzip"`, `"` + hex + `-br"`, `"` + hex + `-zstd"`, `"` + hex + `-deflate"`,
		`W/"` + hex + `-gzip"`, `"other", "` + hex + `-zstd"`,
	} {
		if err := check(header); err != nil {
			t.Errorf("%s: %v", header, err)
		}
	}
	old := strings.Trim(ETag("older"), `"`)
	for _, header := range []string{
		`"` + old + `"`, `W/"` + old + `"`, `"` + old + `-gzip"`,
		`"` + hex + `-foo"`, `"` + hex + `-gzip-gzip"`, `"` + strings.ToUpper(hex) + `-gzip"`, "W/*",
	} {
		if err := check(header); !errors.Is(err, apperr.ErrPrecondition) {
			t.Errorf("%s: %v, want 412", header, err)
		}
	}
	if err := check(""); !errors.Is(err, apperr.ErrPreconditionRequired) {
		t.Errorf("no If-Match: %v, want 428", err)
	}
}
