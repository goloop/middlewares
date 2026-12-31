package middlewares

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The response after a panic does not keep the headers of the response the
// handler did not finish.
func TestRecovererDropsBodyHeaders(t *testing.T) {
	h := Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Header().Set("X-Kept", "1")
		_, _ = w.Write([]byte("partial")) // held back by Compress
		panic("boom")
	}), Recoverer(WithRecoverLogger(slog.New(slog.DiscardHandler))), Compress())
	srv := httptest.NewServer(h)
	defer srv.Close()

	res, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err := io.ReadAll(res.Body); err != nil {
		t.Errorf("read body: %v", err)
	}
	if res.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d", res.StatusCode)
	}
	if v := res.Header.Get("Cache-Control"); v != "" {
		t.Errorf("Cache-Control = %q", v)
	}
	if res.Header.Get("X-Kept") != "1" {
		t.Error("an unrelated header was dropped")
	}
}

// A refused Hijack leaves the response usable, with the status the handler sets.
func TestCompressFailedHijack(t *testing.T) {
	h := Compress()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, _, err := http.NewResponseController(w).Hijack(); err == nil {
			t.Error("Hijack succeeded on a recorder")
		}
		http.Error(w, "no", http.StatusNotImplemented)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rec.Code)
	}
}
