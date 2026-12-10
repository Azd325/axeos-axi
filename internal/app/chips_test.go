package app

import (
	"net/http"
	"strings"
	"testing"
)

// Intent: ROA-4 part asic-chips, one row per chip of hashrateMonitor.asics with
// its total, errorCount and domains.
func TestAsicChips(t *testing.T) {
	// The first chip is the recorded v2.15.3 reading of testdata/info.json.
	const body = `{"hashrateMonitor":{"asics":[{"total":1039.515625,"errorCount":835530,"domains":[253.403076171875,281.32220458984375,216.904296875,285.6220397949219]},{"total":0,"errorCount":0,"domains":[0,0,0,0]}]}}`
	host, calls := scoreboardMiner(t, http.StatusOK, body)
	a := New(func(string) string { return host })

	code, out := execute(t, a, "asic", "--chips")
	want := "count: 2\n" +
		"chips[2]:\n" +
		"  - chip: 0\n" +
		"    hashrate: 1039.515625\n" +
		"    error_count: 835530\n" +
		"    domains[4]: 253.403076171875,281.32220458984375,216.904296875,285.6220397949219\n" +
		"  - chip: 1\n" +
		"    hashrate: 0\n" +
		"    error_count: 0\n" +
		"    domains[4]: 0,0,0,0\n"
	if code != 0 || out != want {
		t.Fatalf("%d\n%s", code, out)
	}
	code, out = execute(t, a, "asic", "--chips", "--fields", "error_count,chip")
	if code != 0 || out != "count: 2\nchips[2]{error_count,chip}:\n  835530,0\n  0,1\n" {
		t.Fatalf("%d\n%s", code, out)
	}
	code, out = execute(t, a, "asic", "--chips", "--json", "--fields", "chip,domains")
	if code != 0 || out != `{"count":2,"chips":[{"chip":0,"domains":[253.403076171875,281.32220458984375,216.904296875,285.6220397949219]},{"chip":1,"domains":[0,0,0,0]}]}`+"\n" {
		t.Fatalf("%d\n%s", code, out)
	}
	if got := strings.Join(calls(), ","); got != "GET /api/system/info,GET /api/system/info,GET /api/system/info" {
		t.Fatal(got)
	}
}

// Intent: ROA-4 part asic-chips, an absent field is a definitive empty state
// with exit code 0, and a failed or unreadable answer is not that state.
func TestAsicChipsResults(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status, code     int
	}{
		{"no monitor", `{"ASICModel":"BM1370"}`, "count: 0\nstate: \"0 ASIC chips reported: the miner sends no hashrateMonitor, which AxeOS sends only while its hashrate monitor runs\"\n", http.StatusOK, 0},
		{"no chip", `{"hashrateMonitor":{"asics":[]}}`, "count: 0\nstate: \"0 ASIC chips reported: the hashrateMonitor of the miner lists no chip\"\n", http.StatusOK, 0},
		{"no list", `{"hashrateMonitor":{}}`, "code: invalid_hashrate_monitor\n", http.StatusOK, 1},
		{"chip not an object", `{"hashrateMonitor":{"asics":[7]}}`, "code: invalid_hashrate_monitor\n", http.StatusOK, 1},
		{"server error", "", "code: miner_read_failed\n", http.StatusInternalServerError, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := scoreboardMiner(t, tc.status, tc.body)
			code, out := execute(t, New(func(string) string { return host }), "asic", "--chips")
			if code != tc.code || !strings.Contains(out, tc.want) || (tc.code == 0 && out != tc.want) {
				t.Fatalf("%d\n%s", code, out)
			}
			if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
				t.Fatal(got)
			}
		})
	}
}

// Intent: ROA-4 part asic-chips, one miner only and --fields selects row columns.
func TestAsicChipsRefusedCallsSendNoRequest(t *testing.T) {
	host, calls := scoreboardMiner(t, http.StatusOK, `{}`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"asic", "--chips", "--host", host, "--host", "192.0.2.11"}, "`asic --chips` takes one miner"},
		{[]string{"asic", "--chips", "--fields", "chip,frequency_mhz"}, "valid fields with --chips: chip,hashrate,error_count,domains"},
		{[]string{"info", "--chips"}, "unknown flag --chips; it is a flag of `asic` only"},
		{[]string{"asic", "--chips", "--confirm"}, "unknown flag --confirm"},
		{[]string{"asic", "--chips", "--bogus"}, "valid flags: --host, --fields, --chips,"},
	} {
		code, out := execute(t, New(func(string) string { return host }), tc.args...)
		if code != 2 || !strings.Contains(out, tc.want) {
			t.Fatalf("%v: %d\n%s", tc.args, code, out)
		}
	}
	if len(calls()) != 0 {
		t.Fatal(calls())
	}
}
