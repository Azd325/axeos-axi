package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	pauseCall  = "POST /api/system/pause"
	resumeCall = "POST /api/system/resume"
)

func miningMiner(t *testing.T, paused any, answer http.HandlerFunc) (string, func() []string) {
	t.Helper()
	info := fixture(t, "info")
	if paused == nil {
		delete(info, "miningPaused")
	} else {
		info["miningPaused"] = paused
	}
	return restartMiner(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/system/info" {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(info); err != nil {
				t.Error(err)
			}
			return
		}
		answer(w, r)
	})
}

func TestMiningPreviewReadsInfoAndSendsNoWrite(t *testing.T) {
	for _, tc := range []struct {
		command, restore, values, effect string
		paused                           bool
	}{
		{"pause", "resume", "mining_paused_present: false\nmining_paused_new: true\n", "the ASIC stops hashing and power drops; a restart resumes mining", false},
		{"resume", "pause", "mining_paused_present: true\nmining_paused_new: false\n", "the ASIC hashes again and power rises", true},
		{"pause", "pause", "mining_paused_present: true\nmining_paused_new: true\n", "the ASIC stops hashing and power drops; a restart resumes mining", true},
		{"resume", "resume", "mining_paused_present: false\nmining_paused_new: false\n", "the ASIC hashes again and power rises", false},
	} {
		host, calls := miningMiner(t, tc.paused, accepted())
		code, out := execute(t, New(noHost), tc.command, "--host", host)
		want := "host: \"" + host + "\"\nrequest: POST /api/system/" + tc.command + "\nsent: false\n" + tc.values +
			"effect: " + tc.effect + "\n" +
			"execute: \"axeos-axi " + tc.command + " --host '" + host + "' --confirm\"\n" +
			"restore: \"axeos-axi " + tc.restore + " --host '" + host + "' --confirm\"\n"
		if code != 0 || out != want {
			t.Errorf("code=%d\n%q\nwant\n%q", code, out, want)
		}
		if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
			t.Errorf("requests=%q", got)
		}
	}
}

func TestMiningConfirmSendsOnePost(t *testing.T) {
	for _, tc := range []struct{ command, reverse, call, result string }{
		{"pause", "resume", pauseCall, "the miner accepted the pause; the ASIC stops hashing and power drops; a restart resumes mining"},
		{"resume", "pause", resumeCall, "the miner accepted the resume; the ASIC hashes again and power rises"},
	} {
		host, calls := restartMiner(t, restartAnswer(http.StatusOK, "application/json", `{"message":"ok"}`))
		code, out := execute(t, New(noHost), tc.command, "--host", host, "--confirm")
		want := "host: \"" + host + "\"\nrequest: POST /api/system/" + tc.command + "\nsent: true\nresult: " + tc.result + "\n" +
			"help[2]: \"Run `axeos-axi info --host '" + host + "' --fields miningPaused` to show miningPaused\",\"Run `axeos-axi " + tc.reverse + " --host '" + host + "' --confirm` to reverse it\"\n"
		if code != 0 || out != want {
			t.Errorf("code=%d\n%q\nwant\n%q", code, out, want)
		}
		if got := strings.Join(calls(), ","); got != tc.call {
			t.Errorf("requests=%q", got)
		}
	}
}

func TestMiningFailures(t *testing.T) {
	redirectRoot := func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) }
	closed := func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}
	for _, tc := range []struct {
		name, code string
		answer     http.HandlerFunc
	}{
		{"the API handler of firmware without the path", "not_supported", restartAnswer(http.StatusNotFound, "application/json", `{"error":"unknown route"}`)},
		{"firmware without an API handler", "not_supported", restartAnswer(http.StatusMethodNotAllowed, "text/plain", "private-identifier")},
		{"captive portal redirect", "not_supported", redirectRoot},
		{"outside the allowed network", "pause_failed", restartAnswer(http.StatusUnauthorized, "text/plain", "Unauthorized")},
		{"closed connection", "pause_unconfirmed", closed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := restartMiner(t, tc.answer)
			code, out := execute(t, New(noHost), "pause", "--host", host, "--confirm")
			if code != 1 || !strings.HasPrefix(out, "error:\n  code: "+tc.code+"\n") || strings.Contains(out, "private-identifier") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			if got := strings.Join(calls(), ","); got != pauseCall {
				t.Fatalf("requests=%q", got)
			}
		})
	}
	code, out := execute(t, New(noHost), "resume", "--host", closedPort(t), "--confirm")
	if code != 1 || !strings.HasPrefix(out, "error:\n  code: resume_not_sent\n") {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestMiningPreviewWithoutMiningPausedIsNotSupported(t *testing.T) {
	for _, command := range []string{"pause", "resume"} {
		host, calls := miningMiner(t, nil, accepted())
		code, out := execute(t, New(noHost), command, "--host", host)
		if code != 1 || !strings.HasPrefix(out, "error:\n  code: not_supported\n  message: "+command+" is not supported by this firmware\n") {
			t.Errorf("code=%d\n%s", code, out)
		}
		if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
			t.Errorf("requests=%q", got)
		}
	}
}

func TestPauseOfSeveralMiners(t *testing.T) {
	first, firstCalls := miningMiner(t, false, accepted())
	second, secondCalls := miningMiner(t, true, accepted())
	code, out := execute(t, New(noHost), onHosts([]string{"pause"}, first, second)...)
	want := "request: POST /api/system/pause\nsent: false\ncount: 2\nfailed: 0\n" +
		fmt.Sprintf("miners[2]{host,mining_paused_present,mining_paused_new,changes,restore,error}:\n  %q,false,true,true,\"axeos-axi resume --host '%s' --confirm\",null\n  %q,true,true,false,\"axeos-axi pause --host '%s' --confirm\",null\n", first, first, second, second) +
		"effect: on each miner the ASIC stops hashing and power drops; a restart resumes mining\n" +
		"execute: \"axeos-axi pause " + hostList(first, second) + " --confirm\"\n"
	if code != 0 || out != want {
		t.Fatalf("code=%d\n%q\nwant\n%q", code, out, want)
	}

	code, out = execute(t, New(noHost), onHosts([]string{"pause", "--confirm"}, first, second)...)
	rows := fmt.Sprintf("miners[2]{host,mining_paused_present,mining_paused_new,result,restore,error}:\n  %q,false,true,changed,\"axeos-axi resume --host '%s' --confirm\",null\n  %q,true,true,changed,\"axeos-axi pause --host '%s' --confirm\",null\n", first, first, second, second)
	if code != 0 || !strings.HasPrefix(out, "request: POST /api/system/pause\nsent: true\ncount: 2\nfailed: 0\nchanged: 2\n"+rows) {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, calls := range []func() []string{firstCalls, secondCalls} {
		if got := strings.Join(calls(), ","); got != "GET /api/system/info,GET /api/system/info,"+pauseCall {
			t.Fatalf("requests=%q", got)
		}
	}
}

func TestResumeOfSeveralMinersSendsNoWriteWhenOneLacksTheState(t *testing.T) {
	first, firstCalls := miningMiner(t, true, accepted())
	second, secondCalls := miningMiner(t, nil, accepted())
	code, out := execute(t, New(noHost), onHosts([]string{"resume", "--confirm"}, first, second)...)
	rows := fmt.Sprintf("miners[2]{host,mining_paused_present,mining_paused_new,result,restore,error}:\n  %q,true,false,not_attempted,null,null\n  %q,null,null,not_attempted,null,not_supported\n", first, second)
	if code != 1 || !strings.HasPrefix(out, "request: POST /api/system/resume\nsent: false\ncount: 2\nfailed: 1\nchanged: 0\n"+rows) {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, calls := range []func() []string{firstCalls, secondCalls} {
		if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
			t.Fatalf("requests=%q", got)
		}
	}
}

func TestPauseOfSeveralMinersStopsAtTheFirstFailedWrite(t *testing.T) {
	first, firstCalls := miningMiner(t, false, restartAnswer(http.StatusNotFound, "text/plain", ""))
	second, secondCalls := miningMiner(t, false, accepted())
	code, out := execute(t, New(noHost), onHosts([]string{"pause", "--confirm"}, first, second)...)
	if code != 1 || !strings.Contains(out, ",failed,\"axeos-axi resume --host '"+first+"' --confirm\",not_supported\n") || !strings.Contains(out, ",not_attempted,null,null\n") {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if got := strings.Join(firstCalls(), ","); got != "GET /api/system/info,"+pauseCall {
		t.Fatalf("requests=%q", got)
	}
	if got := strings.Join(secondCalls(), ","); got != "GET /api/system/info" {
		t.Fatalf("requests=%q", got)
	}
}
