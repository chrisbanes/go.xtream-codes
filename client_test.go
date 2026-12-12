package xtreamcodes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testAuth = `{"user_info":{"auth":1,"is_trial":null,"allowed_output_formats":["m3u8","ts"]},"server_info":{}}`

// fakeServer answers auth with testAuth and each action with responses[action].
// It records the last request so tests can inspect what the client sent.
func fakeServer(t *testing.T, responses map[string]string) (*httptest.Server, func() *http.Request) {
	t.Helper()
	var mu sync.Mutex
	var last *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		last = r
		mu.Unlock()
		if action := r.URL.Query().Get("action"); action != "" {
			_, _ = w.Write([]byte(responses[action]))
			return
		}
		_, _ = w.Write([]byte(testAuth))
	}))
	t.Cleanup(srv.Close)
	return srv, func() *http.Request { mu.Lock(); defer mu.Unlock(); return last }
}

func TestGetEPGDecodesStandardBase64(t *testing.T) {
	srv, _ := fakeServer(t, map[string]string{
		"get_short_epg": `{"epg_listings":[{"title":"SGVsbG8gV29ybGQ=","description":"Pz8+Pw==","has_archive":null}]}`,
	})
	xc, err := NewClient("u", "p", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	epg, err := xc.GetShortEPG("1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(epg[0].Title) != "Hello World" || string(epg[0].Description) != "??>?" {
		t.Fatalf("got title %q description %q", epg[0].Title, epg[0].Description)
	}
}

func TestCredentialsAreEscapedAndConstructorOptionsApplyToAuth(t *testing.T) {
	srv, last := fakeServer(t, nil)
	xc, err := NewClientWithUserAgent(context.Background(), "u", "a&b#c/d", srv.URL, "MyUA")
	if err != nil {
		t.Fatal(err)
	}
	if r := last(); r.URL.Query().Get("password") != "a&b#c/d" || r.UserAgent() != "MyUA" {
		t.Fatalf("auth request sent password %q, user agent %q", r.URL.Query().Get("password"), r.UserAgent())
	}
	if !xc.UserInfo.Auth.bool || xc.UserInfo.IsTrial.bool {
		t.Fatalf("auth=%v is_trial=%v", xc.UserInfo.Auth.bool, xc.UserInfo.IsTrial.bool)
	}
}

func TestNewClientWithContextCancelsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := NewClientWithContext(ctx, "u", "secret", srv.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaks password: %v", err)
	}

	// A request URL that fails to parse must not leak the password either.
	xc := &XtreamClient{Password: "secret", BaseURL: "http://host:port", Context: context.Background()}
	if _, err := xc.sendRequest("x", nil); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected an error without the password, got %v", err)
	}
}

func TestGetStreamURL(t *testing.T) {
	srv, _ := fakeServer(t, map[string]string{
		"get_live_streams": `[{"stream_id":1,"stream_type":"live"},{"stream_id":2,"stream_type":"radio_streams"},{"stream_id":3,"stream_type":"created_live"}]`,
		"get_vod_streams":  `[{"stream_id":4,"stream_type":"movie","container_extension":"mkv"}]`,
	})
	xc, err := NewClient("u", "p/w", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Run both list calls at once: the stream map must be safe for concurrent use.
	var wg sync.WaitGroup
	for _, f := range []func(string) ([]Stream, error){xc.GetLiveStreams, xc.GetVideoOnDemandStreams} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f(""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	for _, c := range []struct {
		id      int
		format  string
		want    string
		wantErr bool
	}{
		{1, "ts", "/live/u/p%2Fw/1.ts", false},
		{2, "m3u8", "/live/u/p%2Fw/2.m3u8", false},
		{3, "ts", "/live/u/p%2Fw/3.ts", false},
		{4, "mkv", "/movie/u/p%2Fw/4.mkv", false},
		{1, "mkv", "", true}, // not in allowed_output_formats
		{99, "ts", "", true}, // unknown stream
	} {
		got, err := xc.GetStreamURL(c.id, c.format)
		if c.wantErr {
			if err == nil {
				t.Errorf("GetStreamURL(%d, %q) = %q, want error", c.id, c.format, got)
			}
		} else if err != nil || got != srv.URL+c.want {
			t.Errorf("GetStreamURL(%d, %q) = %q, %v; want %q", c.id, c.format, got, err, srv.URL+c.want)
		}
	}
}

func TestErrorStatusIsReturned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("action") != "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(testAuth))
	}))
	defer srv.Close()
	xc, err := NewClient("u", "p", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var sce *StatusCodeError
	if _, err := xc.GetLiveCategories(); !errors.As(err, &sce) || sce.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 StatusCodeError, got %v", err)
	}
}

func TestVideoOnDemandInfoAcceptsSingleBackdrop(t *testing.T) {
	srv, _ := fakeServer(t, map[string]string{
		"get_vod_info": `{"info":{"backdrop_path":"x.jpg"},"movie_data":{"stream_id":"4"}}`,
	})
	xc, err := NewClient("u", "p", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	info, err := xc.GetVideoOnDemandInfo("4")
	if err != nil {
		t.Fatal(err)
	}
	if info.Info.BackdropPath.Slice[0] != "x.jpg" || info.MovieData.StreamID != 4 {
		t.Fatalf("got %+v", info)
	}
}

func TestEmptyExpDateRoundTrips(t *testing.T) {
	in := `{"exp_date":""}`
	var u struct {
		ExpDate *Timestamp `json:"exp_date"`
	}
	if err := json.Unmarshal([]byte(in), &u); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(u)
	if string(out) != in {
		t.Fatalf("got %s, want %s", out, in)
	}
}
