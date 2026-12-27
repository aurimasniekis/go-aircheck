package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"syscall"

	"github.com/aurimasniekis/go-x/auth/webapi"
	"github.com/aurimasniekis/go-x/httpmw"
)

// Downloads is where files are served, each as long as its client reads.
const Downloads = Prefix + "/exports/"

// BreakOff ends a download that cannot be finished: it logs why and closes the
// connection, so that the part sent does not pass for the whole.
func BreakOff(ctx context.Context, log *slog.Logger, what string, err error) {
	reason := "it failed"
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, webapi.ErrSessionEnded):
		reason, err = "the session or token ended", cause
	// A write to a client that left can fail before the context ends.
	case cause != nil || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET):
		reason = "the client went away"
	}
	log.WarnContext(ctx, what, "reason", reason, "error", err)
	panic(http.ErrAbortHandler)
}

// AccessLevel is the level of a request in the access log: a warning at most
// for a download that broke off. Anything else is as httpmw has it.
func AccessLevel(rec *httpmw.Record) slog.Level {
	// A real panic is logged by itself, as an "http panic" error.
	if rec.Panicked && rec.Status < http.StatusInternalServerError && strings.HasPrefix(rec.Path, Downloads) {
		return slog.LevelWarn
	}
	return httpmw.DefaultLevel(rec)
}
