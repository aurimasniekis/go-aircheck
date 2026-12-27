package httpapi_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aurimasniekis/go-x/httpmw"

	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
)

// A download that breaks off is a warning in the access log. A panic keeps its
// own error, and the access log is as before for everything else.
func TestAccessLevel(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		panics     any
		want       []string
		errors     int
	}{
		{"a download that broke off", httpapi.Downloads + "playbacks", http.ErrAbortHandler, []string{`"level":"WARN","msg":"http request"`}, 0},
		{"a panic in a download", httpapi.Downloads + "playbacks", "boom", []string{`"level":"ERROR","msg":"http panic"`, `"level":"WARN","msg":"http request"`}, 1},
		{"another response that broke off", httpapi.Prefix + "/changes", http.ErrAbortHandler, []string{`"level":"ERROR","msg":"http request"`}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&out, nil))
			h := httpmw.Chain(httpmw.AccessLog(httpmw.AccessLogConfig{Logger: log, Level: httpapi.AccessLevel}), httpmw.Recover(log, nil))(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
					panic(tc.panics)
				}))
			func() {
				defer func() { _ = recover() }() // net/http closes the connection
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.path, nil))
			}()
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("no %s in %s", want, out.String())
				}
			}
			if got := strings.Count(out.String(), `"level":"ERROR"`); got != tc.errors {
				t.Errorf("%d errors in %s", got, out.String())
			}
		})
	}
}
