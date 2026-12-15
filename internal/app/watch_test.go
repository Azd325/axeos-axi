package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Azd325/axeos-axi/internal/ws/wstest"
)

// Intent of every test here: watch is a view of one miner over /api/ws/live that ends after a time limit and
// follows the rules of VISION.md.

// update is one message of /api/ws/live as ESP-Miner main/http_server/websocket_api.c sends it.
func update(t *testing.T, data any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"event": "update", "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fullUpdate(t *testing.T) string {
	t.Helper()
	return update(t, json.RawMessage(infoFixture))
}

func newLiveMiner(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) (string, func() string) {
	t.Helper()
	var mu sync.Mutex
	var calls []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.URL.Path != "/api/ws/live" {
			http.NotFound(w, r)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(s.Close)
	return s.URL, func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(calls, ",")
	}
}

// holdOpen keeps the connection until the client closes it.
func holdOpen(s *wstest.Session) {
	for {
		if op, _, err := s.ReadFrame(); err != nil || op == 8 {
			return
		}
	}
}

func shortWatch(t *testing.T, unit time.Duration) {
	t.Helper()
	old := watchUnit
	watchUnit = unit
	t.Cleanup(func() { watchUnit = old })
}

func TestWatchPrintsTheLatestValuesAtEachInterval(t *testing.T) {
	shortWatch(t, 200*time.Millisecond)
	host, calls := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) {
		s := wstest.Upgrade(w, r, "")
		defer func() { _ = s.Conn.Close() }()
		s.Text(update(t, map[string]any{"uptimeSeconds": 612447}))
		s.Text(fullUpdate(t))
		time.Sleep(200 * time.Millisecond)
		s.Text(update(t, map[string]any{"hashRate": 900.5, "miningPaused": true}))
		s.Text(update(t, map[string]any{"hashRate": 950.25}))
		time.Sleep(400 * time.Millisecond)
		s.Text(update(t, map[string]any{"power": 5.5, "overheat_mode": 1, "sharesAccepted": 1910}))
		holdOpen(s)
	})
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "4", "--interval", "2")
	rows := strings.Split(out, "row_")
	if code != 0 || !strings.HasPrefix(out, "watch_limit_s: 4\ninterval_s: 2\nrow_1:\n  elapsed_s: 0\n") || len(rows) != 4 {
		t.Fatalf("%d\n%s", code, out)
	}
	for i, want := range [][]string{
		{"hashrate: current=1039.52 GH/s", "temperature: chip=65.12 C; regulator=73.00 C", "power_w: 20.1245117\n", "fan: speed=60.74 %; rpm=4057", "shares: accepted=1908; rejected=11", "overheat: false\n", "paused: false\n"},
		{"elapsed_s: 2\n", "hashrate: current=950.25 GH/s", "power_w: 20.1245117\n", "paused: true\n"},
		{"elapsed_s: 4\n", "hashrate: current=950.25 GH/s", "power_w: 5.5\n", "shares: accepted=1910; rejected=11", "overheat: true\n", "paused: true\n"},
	} {
		for _, value := range want {
			if !strings.Contains(rows[i+1], value) {
				t.Errorf("row %d lacks %q:\n%s", i+1, value, out)
			}
		}
	}
	for _, text := range []string{"rows: 3\n", "ended: time_limit\n"} {
		if !strings.Contains(out, text) {
			t.Errorf("lacks %q:\n%s", text, out)
		}
	}
	for _, private := range []string{"example-miner", "example-worker", "example-fallback", "example-wifi", "02:00:00:00:00:10", "example-bitcoin-address", "pool.example.org"} {
		if strings.Contains(out, private) {
			t.Errorf("%s in default output:\n%s", private, out)
		}
	}
	if calls() != "GET /api/ws/live" {
		t.Fatal(calls())
	}
}

func closingLiveMiner(t *testing.T, messages ...string) string {
	t.Helper()
	host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) {
		s := wstest.Upgrade(w, r, "")
		defer func() { _ = s.Conn.Close() }()
		for _, message := range messages {
			s.Text(message)
		}
		s.Send(8, true, nil)
	})
	return host
}

func TestWatchFieldsPrintPrivateValuesOnlyWhenNamed(t *testing.T) {
	host := closingLiveMiner(t, fullUpdate(t))
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "60", "--fields", "hostname,ssid,power_w")
	want := "row_1:\n  elapsed_s: 0\n  hostname: example-miner\n  ssid: example-wifi\n  power_w: 20.1245117\n"
	if code != 0 || !strings.Contains(out, want) || strings.Contains(out, "hashrate") || !strings.Contains(out, "ended: closed_by_miner\n") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchUnknownFieldIsAUsageError(t *testing.T) {
	host := closingLiveMiner(t, fullUpdate(t))
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "60", "--fields", "nonsense")
	if code != 2 || !strings.Contains(out, "code: unknown_field") || !strings.Contains(out, "unknown field nonsense") || strings.Contains(out, "row_") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchReadsADocumentLargerThanALogFrame(t *testing.T) {
	var info map[string]any
	if err := json.Unmarshal(infoFixture, &info); err != nil {
		t.Fatal(err)
	}
	// A block can pay many outputs, and the firmware sends the whole document in one frame.
	outputs := info["coinbaseOutputs"].([]any)
	for range 400 {
		outputs = append(outputs, outputs[0])
	}
	info["coinbaseOutputs"] = outputs
	message := update(t, info)
	if len(message) <= 16<<10 {
		t.Fatalf("message of %d bytes does not test the limit", len(message))
	}
	code, out := execute(t, New(noHost), "watch", "--host", closingLiveMiner(t, message), "--for", "60")
	if code != 0 || !strings.Contains(out, "rows: 1\n") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchWithoutTheFullDocumentPrintsNoRow(t *testing.T) {
	host := closingLiveMiner(t, update(t, map[string]any{"uptimeSeconds": 612448}))
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "60")
	if code != 0 || strings.Contains(out, "row_") || !strings.Contains(out, "rows: 0\n") || !strings.Contains(out, "ended: closed_by_miner\n") || !strings.Contains(out, "state: \"0 rows: no full state arrived from the miner\"\n") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchSilentMinerIsALostConnection(t *testing.T) {
	shortWatch(t, 100*time.Millisecond)
	old := watchSilence
	watchSilence = 350 * time.Millisecond
	t.Cleanup(func() { watchSilence = old })
	host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) {
		s := wstest.Upgrade(w, r, "")
		defer func() { _ = s.Conn.Close() }()
		s.Text(fullUpdate(t))
		holdOpen(s)
	})
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "100", "--interval", "1")
	if code != 1 || !strings.Contains(out, "code: connection_lost\n") || !strings.Contains(out, "the miner sent no update for") || strings.Contains(out, "row_5") || strings.Contains(out, "ended:") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchInterruptEndsCleanly(t *testing.T) {
	closed := make(chan byte, 1)
	host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) {
		s := wstest.Upgrade(w, r, "")
		defer func() { _ = s.Conn.Close() }()
		s.Text(fullUpdate(t))
		_ = s.Conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		op, _, _ := s.ReadFrame()
		closed <- op
	})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	var b bytes.Buffer
	code := New(noHost).Run(ctx, []string{"watch", "--host", host, "--for", "60"}, &b)
	if code != 0 || !strings.Contains(b.String(), "rows: 1\n") || !strings.Contains(b.String(), "ended: interrupted\n") {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if op := <-closed; op != 8 {
		t.Fatalf("client sent opcode %d, not a close frame", op)
	}
}

func TestWatchInterruptDuringHandshakeEndsCleanly(t *testing.T) {
	release := make(chan struct{})
	host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	var b bytes.Buffer
	code := New(noHost).Run(ctx, []string{"watch", "--host", host, "--for", "60"}, &b)
	if code != 0 || !strings.Contains(b.String(), "rows: 0\n") || !strings.Contains(b.String(), "ended: interrupted\n") || strings.Contains(b.String(), "miner_read_failed") {
		t.Fatalf("%d\n%s", code, b.String())
	}
}

func TestWatchBrokenStream(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		stream     func(*wstest.Session)
	}{
		{"no close frame", "connection_lost", func(*wstest.Session) {}},
		{"not JSON", "protocol_error", func(s *wstest.Session) { s.Text("I (1) a log line\n"); holdOpen(s) }},
		{"binary frame", "protocol_error", func(s *wstest.Session) { s.Send(2, true, []byte("a")); holdOpen(s) }},
		{"null", "protocol_error", func(s *wstest.Session) { s.Text(`null`); holdOpen(s) }},
		{"empty object", "protocol_error", func(s *wstest.Session) { s.Text(`{}`); holdOpen(s) }},
		{"update without data", "protocol_error", func(s *wstest.Session) { s.Text(`{"event":"update"}`); holdOpen(s) }},
		{"data without event", "protocol_error", func(s *wstest.Session) { s.Text(`{"data":{}}`); holdOpen(s) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) {
				s := wstest.Upgrade(w, r, "")
				defer func() { _ = s.Conn.Close() }()
				s.Text(fullUpdate(t))
				tc.stream(s)
			})
			code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "60")
			if code != 1 || !strings.Contains(out, "row_1:\n") || !strings.Contains(out, "rows: 1\n") || !strings.Contains(out, "code: "+tc.code+"\n") || strings.Contains(out, "ended:") || strings.Contains(out, "a log line") {
				t.Fatalf("%d\n%s", code, out)
			}
		})
	}
}

func TestWatchOpenErrors(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		handler    http.HandlerFunc
	}{
		{"429", "connections_full", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "full", http.StatusTooManyRequests) }},
		{"404", "not_supported", http.NotFound},
		{"302 to root", "not_supported", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) }},
		{"401", "access_refused", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusUnauthorized) }},
		{"500", "handshake_failed", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", http.StatusInternalServerError) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := newLiveMiner(t, tc.handler)
			code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "5")
			if code != 1 || !strings.HasPrefix(out, "error:\n  code: "+tc.code+"\n") || !strings.Contains(out, "\nhelp: ") {
				t.Fatalf("%d\n%s", code, out)
			}
			if calls() != "GET /api/ws/live" {
				t.Fatal(calls())
			}
		})
	}
}

func TestWatchAgainHintKeepsTheFlagsOfTheCall(t *testing.T) {
	host, _ := newLiveMiner(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "full", http.StatusTooManyRequests) })
	code, out := execute(t, New(noHost), "watch", "--host", host, "--for", "5", "--interval", "2", "--fields", "hashrate,power_w")
	want := "Run `axeos-axi watch --host '" + host + "' --for 5 --interval 2 --fields hashrate,power_w` to watch again"
	if code != 1 || !strings.Contains(out, want) {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestWatchUsageErrorsMakeNoConnection(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"watch"}, "watch requires --for <seconds>"},
		{[]string{"watch", "--interval", "2"}, "watch requires --for <seconds>"},
		{[]string{"watch", "--for", "0"}, "--for requires whole seconds from 1 to 300"},
		{[]string{"watch", "--for", "301"}, "--for requires whole seconds from 1 to 300"},
		{[]string{"watch", "--for", "5", "--interval", "0"}, "--interval requires whole seconds from 1 to 300"},
		{[]string{"watch", "--for", "5", "--for", "6"}, "--for was given more than once"},
		{[]string{"watch", "--for", "5", "--confirm"}, "unknown flag --confirm"},
		{[]string{"info", "--for", "5"}, "unknown flag --for; it is a flag of `watch` only"},
		{[]string{"logs", "--interval", "5"}, "unknown flag --interval; it is a flag of `watch` only"},
		{[]string{"watch", "--for", "5", "--host", "192.0.2.10", "--host", "192.0.2.11"}, "`watch` takes one miner"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			host, calls := newLiveMiner(t, func(http.ResponseWriter, *http.Request) {})
			code, out := execute(t, New(func(string) string { return host }), tc.args...)
			if code != 2 || !strings.Contains(out, tc.want) || calls() != "" {
				t.Fatalf("%d\n%s\n%s", code, out, calls())
			}
		})
	}
}

func TestWatchHelpOffline(t *testing.T) {
	code, out := execute(t, New(func(string) string { return "http://127.0.0.1:1" }), "watch", "--help")
	for _, want := range []string{"--for <seconds>; required", "--interval <seconds>", "default 5", "elapsed_s,hashrate,temperature,power_w,fan,shares,overheat,paused", "1 of the 10 WebSocket places", "ended"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
}
