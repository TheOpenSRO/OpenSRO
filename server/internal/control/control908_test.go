package control

// Round 908: GET /v1/events over httptest with the GM console's real rules
// (the session layer is a fake, so its kicked events are cmd/server's
// test's): the API's mute, ban and unban appear once each with who did
// them, the long poll returns as soon as one comes, a device ban carries
// the tag only, a reader of another boot is reset, the parameters are
// checked, the counter counts, and no secret reaches an answer.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
)

// feed908 reads the feed after next and returns its events and the new
// place.
func (f *fixture) feed908(after string) ([]map[string]any, map[string]any) {
	f.t.Helper()
	code, m := f.do("GET", "/v1/events?after="+after, "")
	if code != 200 {
		f.t.Fatalf("events after %s: %d %v", after, code, m)
	}
	var out []map[string]any
	for _, e := range m["events"].([]any) {
		out = append(out, e.(map[string]any))
	}
	return out, m
}

// next908 is a page's next, as the next request's after.
func next908(m map[string]any) string {
	n, _ := m["next"].(float64)
	return strconv.FormatUint(uint64(n), 10)
}

func countEvents908(t *testing.T, kind string) float64 {
	t.Helper()
	mfs, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "opensro_control_events_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "kind" && l.GetValue() == kind {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestControl908Events(t *testing.T) {
	f := newFixture(t, "")
	_, m := f.feed908("latest")
	boot, _ := m["boot"].(string)
	if len(boot) != 16 || m["reset"] != false {
		t.Fatalf("the first page %v", m)
	}
	place := next908(m)
	mutedBefore := countEvents908(t, events.KindMuted)

	// The API's mute: one muted event, by the token's name.
	if code, m := f.do("POST", "/v1/mute", `{"character":"Bram","minutes":10,"reason":"spam"}`); code != 200 {
		t.Fatalf("mute %d %v", code, m)
	}
	evs, m := f.feed908(place + "&boot=" + boot)
	if len(evs) != 1 {
		t.Fatalf("after the mute: %v", evs)
	}
	e := evs[0]
	if e["kind"] != "muted" || e["code"] != "account" || e["account"] != "bob" || e["character"] != "Bram" || e["by"] != "control:panel" ||
		e["reason"] != "spam" || e["until"] == nil || e["serial"] == nil || e["time"] == nil {
		t.Fatalf("the muted event %v", e)
	}
	if _, err := time.Parse(time.RFC3339, e["time"].(string)); err != nil {
		t.Fatalf("time %v: %v", e["time"], err)
	}
	if countEvents908(t, events.KindMuted) != mutedBefore+1 {
		t.Fatalf("opensro_control_events_total{kind=muted} %v, was %v", countEvents908(t, events.KindMuted), mutedBefore)
	}
	place = next908(m)

	// A refused mute (already muted) is no event: the audit line has it.
	if code, _ := f.do("POST", "/v1/mute", `{"character":"Bram","minutes":10}`); code != 409 {
		t.Fatalf("the second mute: %d", code)
	}
	if evs, _ := f.feed908(place); len(evs) != 0 {
		t.Fatalf("a refused mute made %v", evs)
	}

	// The long poll: waiting, then the ban comes and the answer with it.
	type answer struct {
		code int
		body string
		took time.Duration
	}
	got := make(chan answer, 1)
	go func() {
		start := time.Now()
		req, _ := http.NewRequest("GET", f.srv.URL+"/v1/events?wait=20&after="+place+"&boot="+boot, nil)
		req.Header.Set("Authorization", "Bearer "+secret906)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			got <- answer{code: -1, body: err.Error()}
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		got <- answer{resp.StatusCode, string(b), time.Since(start)}
	}()
	time.Sleep(300 * time.Millisecond)
	select {
	case a := <-got:
		t.Fatalf("the long poll answered before any event: %+v", a)
	default:
	}
	if code, m := f.do("POST", "/v1/ban", `{"account":"bob","forever":true,"reason":"botting"}`); code != 200 {
		t.Fatalf("ban %d %v", code, m)
	}
	select {
	case a := <-got:
		if a.code != 200 || !strings.Contains(a.body, `"kind":"banned"`) || !strings.Contains(a.body, `"forever":true`) ||
			!strings.Contains(a.body, `"by":"control:panel"`) || a.took > 5*time.Second {
			t.Fatalf("the long poll: %+v", a)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the long poll did not return after the ban")
	}
	evs, m = f.feed908(place)
	if len(evs) != 1 || evs[0]["kind"] != "banned" || evs[0]["account"] != "bob" {
		t.Fatalf("after the ban %v", evs)
	}
	place = next908(m)

	// Unmute, unban: one event each.
	f.do("POST", "/v1/unmute", `{"account":"bob"}`)
	f.do("POST", "/v1/unban", `{"account":"bob"}`)
	evs, m = f.feed908(place)
	if len(evs) != 2 || evs[0]["kind"] != "unmuted" || evs[1]["kind"] != "unbanned" || evs[1]["by"] != "control:panel" {
		t.Fatalf("unmute, unban %v", evs)
	}
	place = next908(m)

	// A device ban: its tag only, never the whole id.
	if code, m := f.do("POST", "/v1/ban", `{"device":"`+dev906.Tag()+`","minutes":30}`); code != 200 {
		t.Fatalf("device ban %d %v", code, m)
	}
	code, all, _ := f.doRaw("GET", "/v1/events?after="+place)
	if code != 200 || !strings.Contains(all, `"device":"`+dev906.Tag()+`"`) || strings.Contains(all, dev906.Hex()) ||
		!strings.Contains(all, `"code":"device"`) || !strings.Contains(all, `"character":"Aria"`) {
		t.Fatalf("the device ban's event: %s", all)
	}

	// Another boot's reader starts over from the oldest held.
	if _, m := f.feed908(place + "&boot=0123456789abcdef"); m["reset"] != true {
		t.Fatalf("another boot: %v", m)
	}
	// "latest" waits for what comes next only; with nothing, the wait ends
	// empty.
	start := time.Now()
	code, m = f.do("GET", "/v1/events?after=latest&wait=1", "")
	if code != 200 || len(m["events"].([]any)) != 0 || time.Since(start) < 900*time.Millisecond {
		t.Fatalf("latest, wait 1: %d %v", code, m)
	}

	// The parameters.
	for _, q := range []string{"after=x", "after=-1", "limit=0", "limit=1001", "wait=31", "wait=-1", "wait=x", "boot=zz", "boot=0123456789ABCDEF", "foo=1"} {
		if code, m := f.do("GET", "/v1/events?"+q, ""); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("?%s: %d %v", q, code, m)
		}
	}
	if code, m := f.do("POST", "/v1/events", ""); code != 405 {
		t.Errorf("POST: %d %v", code, m)
	}
	if code, m := f.do("GET", "/v1/events?limit=1", ""); code != 200 || len(m["events"].([]any)) != 1 {
		t.Errorf("limit 1: %d %v", code, m)
	}

	// No secret anywhere: not in an answer, not in the log.
	_, all, _ = f.doRaw("GET", "/v1/events")
	if strings.Contains(all, secret906) || strings.Contains(f.log.String(), secret906) {
		t.Fatal("the secret reached an answer or the log")
	}
}

// doRaw is one request with the panel's token, its body as text.
func (f *fixture) doRaw(method, path string) (int, string, http.Header) {
	f.t.Helper()
	req, _ := http.NewRequest(method, f.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+secret906)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

// Without a feed the endpoint is 503, as every missing part is.
func TestControl908EventsUnavailable(t *testing.T) {
	tokens, _ := ParseTokens([]byte("panel:" + secret906 + "\n"))
	srv, err := New(Config{Tokens: tokens}, Deps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", "/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+secret906)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), "unavailable") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
