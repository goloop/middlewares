package middlewares

import (
	"bytes"
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A range of a resource is sent as it is: its Content-Range counts bytes of
// the plain representation.
func TestCompressLeavesPartialContentAlone(t *testing.T) {
	content := strings.Repeat("0123456789", 500)
	h := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content))
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=10-2999")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q on a range", enc)
	}
	if got := rec.Body.String(); got != content[10:3000] {
		t.Errorf("body is not the requested range: %d bytes", len(got))
	}

	// The whole resource is still compressed.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("whole resource is not compressed")
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := io.ReadAll(zr); string(plain) != content {
		t.Errorf("whole resource does not survive: %d bytes", len(plain))
	}
}

// A flush before the first byte does not decide the content type.
func TestCompressFlushBeforeBodyDoesNotGuessType(t *testing.T) {
	h := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		io.WriteString(w, "<!DOCTYPE html><html><body>hi</body></html>")
	}))

	srv := httptest.NewServer(h)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if ct := resp.Header.Get("Content-Type"); ct != "" {
		t.Errorf("Content-Type = %q, want none, as without the middleware", ct)
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding = %q", enc)
	}
	if !strings.Contains(string(body), "<body>hi</body>") {
		t.Errorf("body = %q", body)
	}
}

// A flush after the type is known still compresses the stream.
func TestCompressFlushWithKnownTypeCompresses(t *testing.T) {
	h := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.(http.Flusher).Flush()
		io.WriteString(w, `{"a":1}`)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("stream is not compressed")
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := io.ReadAll(zr); string(plain) != `{"a":1}` {
		t.Errorf("body = %q", plain)
	}
}

func TestCORSOriginIsMatchedInItsCanonicalForm(t *testing.T) {
	h := CORS(WithAllowedOrigins("https://App.Example.com/"))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	for origin, want := range map[string]string{
		"https://app.example.com":      "https://app.example.com",
		"https://app.example.com.evil": "",
		"http://app.example.com":       "",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("origin %q: allowed %q, want %q", origin, got, want)
		}
	}
}

// A request whose handler panics still gets its line, and the panic goes on.
func TestLoggerLogsARequestThatPanics(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	h := Logger(WithLogger(logger))(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { panic("boom") }))

	func() {
		defer func() {
			if rec := recover(); rec != "boom" {
				t.Errorf("recovered %v, want the handler's panic", rec)
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	}()

	line := buf.String()
	if !strings.Contains(line, "path=/x") || !strings.Contains(line, "status=500") {
		t.Errorf("log line = %q", line)
	}

	// A response that had started keeps the status the client saw.
	buf.Reset()
	h = Logger(WithLogger(logger))(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			panic("late")
		}))
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/y", nil))
	}()
	if !strings.Contains(buf.String(), "status=202") {
		t.Errorf("log line = %q", buf.String())
	}

	// Inside Recoverer the pair works in either order.
	buf.Reset()
	rec := httptest.NewRecorder()
	Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") }),
		Recoverer(WithRecoverLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))),
		Logger(WithLogger(logger)),
	).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/z", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(buf.String(), "status=500") {
		t.Errorf("code = %d, log = %q", rec.Code, buf.String())
	}
}

func TestKeyByIPGroupsAClientNotAnAddress(t *testing.T) {
	key := KeyByIP()
	for remote, want := range map[string]string{
		"203.0.113.7:4000":             "203.0.113.7",
		"[::ffff:203.0.113.7]:4000":    "203.0.113.7",
		"[2001:db8:1:2:aaaa::1]:4000":  "2001:db8:1:2::/64",
		"[2001:db8:1:2:bbbb:cccc::]:1": "2001:db8:1:2::/64",
		"[2001:db8:1:3::1]:4000":       "2001:db8:1:3::/64",
		"[fe80::1%eth0]:4000":          "fe80::/64",
		"not-an-address":               "not-an-address",
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = remote
		if got := key(r); got != want {
			t.Errorf("%s -> %q, want %q", remote, got, want)
		}
	}
}

// A client that changes its address inside its own network does not get a
// new budget each time.
func TestRateLimitHoldsAcrossAddressesOfOneNetwork(t *testing.T) {
	h := RateLimit(RateLimitConfig{Limit: 2, Window: time.Minute})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	codes := make([]int, 0, 4)
	for _, host := range []string{"1", "2", "3", "4"} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "[2001:db8:9:9::" + host + "]:5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		codes = append(codes, rec.Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != 429 || codes[3] != 429 {
		t.Errorf("codes = %v", codes)
	}
}

func TestRealIPReadsEntriesWithPortsAndBrackets(t *testing.T) {
	for xff, want := range map[string]string{
		"198.51.100.4:51234":          "198.51.100.4",
		"[2001:db8::5]:443":           "2001:db8::5",
		"[2001:db8::5]":               "2001:db8::5",
		"6.6.6.6, 198.51.100.4:51234": "198.51.100.4",
		"198.51.100.4, garbage":       "10.0.0.1",
		"198.51.100.4:port":           "10.0.0.1",
	} {
		var got string
		h := RealIP(WithTrustedProxies("10.0.0.0/8"), WithoutRealIPHeader())(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = RealIPFrom(r.Context())
			}))
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "10.0.0.1:9999"
		r.Header.Set("X-Forwarded-For", xff)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != want {
			t.Errorf("X-Forwarded-For %q -> %q, want %q", xff, got, want)
		}
	}
}
