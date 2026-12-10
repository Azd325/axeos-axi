package app

import (
	"strings"
	"testing"
)

func healthInfo(t *testing.T, changes map[string]any) map[string]any {
	t.Helper()
	info := fixture(t, "info")
	for k, v := range changes {
		if v == deleted {
			delete(info, k)
			continue
		}
		info[k] = v
	}
	return info
}

const deleted = "\x00deleted"

func ruleRow(t *testing.T, out, rule string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), rule+",") {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("no row for %s in\n%s", rule, out)
	return ""
}

func TestHealthRules(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes map[string]any
		verdict string
		exit    int
		rule    string
		result  string
		reason  string
	}{
		{"all ok", nil, "healthy", 0, "hashrate", "ok", ""},
		{"power fault", map[string]any{"power_fault": "VIN low"}, "unhealthy", 3, "power_fault", "failed", "the miner reports a power fault"},
		{"hardware fault", map[string]any{"hardware_fault": "Fan Control Failed (Auto)"}, "unhealthy", 3, "hardware_fault", "failed", "the miner reports a hardware fault"},
		{"overheat mode", map[string]any{"overheat_mode": 1}, "unhealthy", 3, "overheat_mode", "failed", "overheat mode is active"},
		{"mining paused", map[string]any{"miningPaused": true}, "unhealthy", 3, "mining_paused", "failed", "mining is paused"},
		{"fallback pool", map[string]any{"isUsingFallbackStratum": 1}, "unhealthy", 3, "fallback_pool", "failed", "the miner runs on the fallback pool"},
		{"low hashrate", map[string]any{"hashRate_1h": 856.0}, "unhealthy", 3, "hashrate", "failed", "1h hashrate is 79.92% of the expected hashrate"},
		{"hashrate above the failed limit", map[string]any{"hashRate_1h": 857.0}, "degraded", 4, "hashrate", "degraded", "1h hashrate is 80.01% of the expected hashrate"},
		{"many rejected shares", map[string]any{"sharesAccepted": 94, "sharesRejected": 6}, "unhealthy", 3, "rejected_shares", "failed", "6.00% of all shares are rejected"},
		{"rejected shares at the failed limit", map[string]any{"sharesAccepted": 95, "sharesRejected": 5}, "degraded", 4, "rejected_shares", "degraded", "5.00% of all shares are rejected"},
		{"fan stopped while hashing", map[string]any{"fanrpm": 0}, "unhealthy", 3, "fan", "failed", "the fan reads 0 rpm while the miner hashes at 1039.52 GH/s"},
		{"fan stopped without hashing", map[string]any{"fanrpm": 0, "hashRate": 0}, "healthy", 0, "fan", "ok", ""},
		{"second fan is not judged", map[string]any{"boardVersion": "302", "fan2rpm": 0}, "healthy", 0, "fan", "ok", ""},
		{"first 10 minutes hashrate", map[string]any{"uptimeSeconds": 599, "hashRate_1h": 10.0}, "healthy", 0, "hashrate", "too_early", "uptime 599 s is below 600 s; too early to judge"},
		{"first 10 minutes shares", map[string]any{"uptimeSeconds": 599, "sharesAccepted": 10, "sharesRejected": 10}, "healthy", 0, "rejected_shares", "too_early", "uptime 599 s is below 600 s; too early to judge"},
		{"10 minutes of uptime", map[string]any{"uptimeSeconds": 600, "hashRate_1h": 10.0}, "unhealthy", 3, "hashrate", "failed", "1h hashrate is 0.93% of the expected hashrate"},
		{"zero shares", map[string]any{"sharesAccepted": 0, "sharesRejected": 0}, "healthy", 0, "rejected_shares", "too_early", "no share was submitted yet; too early to judge"},
		{"few shares", map[string]any{"sharesAccepted": 5, "sharesRejected": 5}, "unhealthy", 3, "rejected_shares", "failed", "50.00% of all shares are rejected"},
		{"hashrate value stays below the limit", map[string]any{"hashRate_1h": 856.796}, "unhealthy", 3, "hashrate", "failed", "1h hashrate is 79.99% of the expected hashrate"},
		{"rejected just above the limit", map[string]any{"sharesAccepted": 18999, "sharesRejected": 1001}, "unhealthy", 3, "rejected_shares", "failed", "5.01% of all shares are rejected"},
		{"fault wins over too early", map[string]any{"uptimeSeconds": 30, "miningPaused": true}, "unhealthy", 3, "mining_paused", "failed", "mining is paused"},
		{"chip temperature not initialized", map[string]any{"temp": -1.0}, "unknown", 1, "chip_temperature", "unknown", "temp is below 0 C"},
		{"regulator temperature not initialized", map[string]any{"vrTemp": -1.0}, "unknown", 1, "regulator_temperature", "unknown", "vrTemp is below 0 C"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := miner(t, healthInfo(t, tc.changes))
			code, out := execute(t, New(func(string) string { return host }), "health")
			if code != tc.exit || !strings.HasPrefix(out, "verdict: "+tc.verdict+"\n") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			row := ruleRow(t, out, tc.rule)
			if !strings.Contains(row, ","+tc.result+",") || (tc.reason != "" && !strings.HasSuffix(row, tc.reason)) || (tc.reason == "" && !strings.HasSuffix(row, ",null")) {
				t.Fatalf("row %q, want result %s reason %q", row, tc.result, tc.reason)
			}
			if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
				t.Fatalf("requests=%s", got)
			}
		})
	}
}

func TestHealthOmittedFieldsAreUnknown(t *testing.T) {
	for _, tc := range []struct {
		omitted []string
		rules   []string
	}{
		{[]string{"overheat_mode"}, []string{"overheat_mode"}},
		{[]string{"miningPaused"}, []string{"mining_paused"}},
		{[]string{"isUsingFallbackStratum"}, []string{"fallback_pool"}},
		{[]string{"hashRate_1h"}, []string{"hashrate"}},
		{[]string{"expectedHashrate"}, []string{"hashrate"}},
		{[]string{"sharesAccepted"}, []string{"rejected_shares"}},
		{[]string{"sharesRejected"}, []string{"rejected_shares"}},
		{[]string{"fanrpm"}, []string{"fan"}},
		{[]string{"hashRate"}, []string{"fan"}},
		{[]string{"temp"}, []string{"chip_temperature"}},
		{[]string{"vrTemp"}, []string{"regulator_temperature"}},
		{[]string{"autofanspeed"}, []string{"reduced_after_overheat"}},
		{[]string{"uptimeSeconds"}, []string{"power_fault", "hardware_fault", "hashrate", "rejected_shares"}},
	} {
		t.Run(strings.Join(tc.omitted, ","), func(t *testing.T) {
			changes := map[string]any{}
			for _, name := range tc.omitted {
				changes[name] = deleted
			}
			host, _ := miner(t, healthInfo(t, changes))
			code, out := execute(t, New(func(string) string { return host }), "health")
			if code != 1 || !strings.HasPrefix(out, "verdict: unknown\nunknown: ") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			for _, rule := range tc.rules {
				if row := ruleRow(t, out, rule); !strings.Contains(row, ",unknown,unknown,") {
					t.Errorf("row %q is not unknown", row)
				}
			}
		})
	}
}

func TestHealthFailedWinsOverUnknown(t *testing.T) {
	host, _ := miner(t, healthInfo(t, map[string]any{"miningPaused": true, "fanrpm": deleted}))
	code, out := execute(t, New(func(string) string { return host }), "health")
	if code != 3 || !strings.HasPrefix(out, "verdict: unhealthy\nfailed: mining_paused\nunknown: fan\n") {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestHealthJSON(t *testing.T) {
	host, _ := miner(t, healthInfo(t, map[string]any{"miningPaused": true}))
	code, out := execute(t, New(func(string) string { return host }), "health", "--json")
	if code != 3 || !strings.HasPrefix(out, `{"verdict":"unhealthy"`) {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestHealthReadFailureIsNotUnhealthy(t *testing.T) {
	code, out := execute(t, New(func(string) string { return "http://127.0.0.1:1" }), "health")
	if code != 1 || !strings.Contains(out, "miner_read_failed") || strings.Contains(out, "verdict") {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestHealthUsageErrorsSendNoRequest(t *testing.T) {
	host, calls := miner(t, fixture(t, "info"))
	for _, args := range [][]string{{"health", "--bogus"}, {"health", "--fields", "hostname"}, {"health", "--confirm"}, {"health", "--limit", "5"}} {
		code, out := execute(t, New(func(string) string { return host }), args...)
		if code != 2 || !strings.Contains(out, "valid flags: --host, --json") {
			t.Errorf("%v: code=%d\n%s", args, code, out)
		}
	}
	if len(calls()) != 0 {
		t.Fatalf("requests=%v", calls())
	}
}

func TestHealthHelpStatesRulesAndLimits(t *testing.T) {
	code, out := execute(t, New(noHost), "health", "--help")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{"80%", "90%", "5%", "2%", "70 C", "67 C", "90 C", "87 C", "600 s", "exit 3", "exit 4", "degraded when no rule failed", "power_fault", "hardware_fault", "overheat_mode", "mining_paused", "fallback_pool", "hashrate", "chip_temperature", "regulator_temperature", "rejected_shares", "reduced_after_overheat", "stores no frequency", "second fan is not judged", "no flag changes them"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
	_, home := execute(t, New(noHost), "--help")
	if !strings.Contains(home, "logs, health, discover") {
		t.Errorf("home help lacks health in the command list")
	}
}

func TestOnlyHealthPrintsAVerdict(t *testing.T) {
	host, _ := miner(t, healthInfo(t, map[string]any{"miningPaused": true}))
	for _, command := range []string{"", "info", "asic", "stats", "firmware", "scoreboard"} {
		args := []string{}
		if command != "" {
			args = append(args, command)
		}
		_, out := execute(t, New(func(string) string { return host }), args...)
		if strings.HasPrefix(out, "verdict:") || strings.Contains(out, "\nverdict:") {
			t.Errorf("%q prints a verdict:\n%s", command, out)
		}
	}
}

func TestHealthDegradedTier(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes map[string]any
		verdict string
		exit    int
		rule    string
		result  string
		reason  string
		limit   string
	}{
		{"hashrate at 90 percent", map[string]any{"hashRate_1h": 963.9}, "healthy", 0, "hashrate", "ok", "", "90%"},
		{"hashrate just below 90 percent", map[string]any{"hashRate_1h": 963.8}, "degraded", 4, "hashrate", "degraded", "1h hashrate is 89.99% of the expected hashrate", "90%"},
		{"hashrate at 80 percent", map[string]any{"hashRate_1h": 856.8}, "degraded", 4, "hashrate", "degraded", "1h hashrate is 80.00% of the expected hashrate", "80%"},
		{"rejected shares at 2 percent", map[string]any{"sharesAccepted": 98, "sharesRejected": 2}, "healthy", 0, "rejected_shares", "ok", "", "2%"},
		{"rejected shares just above 2 percent", map[string]any{"sharesAccepted": 97, "sharesRejected": 3}, "degraded", 4, "rejected_shares", "degraded", "3.00% of all shares are rejected", "2%"},
		{"chip at 70 C", map[string]any{"temp": 70.0}, "degraded", 4, "chip_temperature", "degraded", "chip temperature is 70.0 C", "ok again below 67 C"},
		{"chip in the clear band", map[string]any{"temp": 68.0}, "healthy", 0, "chip_temperature", "ok", "", "ok again below 67 C"},
		{"regulator at 90 C", map[string]any{"vrTemp": 90.0}, "degraded", 4, "regulator_temperature", "degraded", "regulator temperature is 90.0 C", "ok again below 87 C"},
		{"regulator in the clear band", map[string]any{"vrTemp": 88.0}, "healthy", 0, "regulator_temperature", "ok", "", "ok again below 87 C"},
		{"manual fan at 100 percent", map[string]any{"autofanspeed": 0, "fanspeed": 100.0, "frequency": 425.0}, "degraded", 4, "reduced_after_overheat", "degraded", "the fan is manual at 100% and no earlier frequency is remembered", "stores no frequency"},
		{"automatic fan clears a forced speed", map[string]any{"autofanspeed": 1, "fanspeed": 100.0, "frequency": 425.0}, "healthy", 0, "reduced_after_overheat", "ok", "", "frequency is back"},
		{"manual fan below 100 percent", map[string]any{"autofanspeed": 0, "fanspeed": 50.0}, "healthy", 0, "reduced_after_overheat", "ok", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := miner(t, healthInfo(t, tc.changes))
			code, out := execute(t, New(func(string) string { return host }), "health")
			if code != tc.exit || !strings.HasPrefix(out, "verdict: "+tc.verdict+"\n") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			row := ruleRow(t, out, tc.rule)
			if !strings.Contains(row, ","+tc.result+",") || (tc.reason != "" && !strings.HasSuffix(row, tc.reason)) || (tc.reason == "" && !strings.HasSuffix(row, ",null")) {
				t.Fatalf("row %q, want result %s reason %q", row, tc.result, tc.reason)
			}
			if tc.limit != "" && !strings.Contains(row, tc.limit) {
				t.Fatalf("row %q lacks limit %q", row, tc.limit)
			}
			if got := strings.Join(calls(), ","); got != "GET /api/system/info" {
				t.Fatalf("requests=%s", got)
			}
		})
	}
}

func TestHealthDegradedWinsOverUnknown(t *testing.T) {
	host, _ := miner(t, healthInfo(t, map[string]any{"temp": 70.0, "fanrpm": deleted}))
	code, out := execute(t, New(func(string) string { return host }), "health")
	if code != 4 || !strings.HasPrefix(out, "verdict: degraded\ndegraded: chip_temperature\nunknown: fan\n") {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestHealthFailedWinsOverDegraded(t *testing.T) {
	host, _ := miner(t, healthInfo(t, map[string]any{"miningPaused": true, "temp": 71.0}))
	code, out := execute(t, New(func(string) string { return host }), "health")
	if code != 3 || !strings.HasPrefix(out, "verdict: unhealthy\nfailed: mining_paused\ndegraded: chip_temperature\n") {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

func TestHealthPrintedValuesDoNotReachTheLimit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes map[string]any
		rule    string
		want    string
	}{
		{"exact share", map[string]any{"sharesAccepted": 989, "sharesRejected": 11}, "rejected_shares", "11 of 1000 shares (1.10%)"},
		{"failed share", map[string]any{"sharesAccepted": 18999, "sharesRejected": 1001}, "rejected_shares", "1001 of 20000 shares (5.01%)"},
		{"failed hashrate", map[string]any{"hashRate_1h": 856.796}, "hashrate", "856.79 GH/s"},
		{"failed hashrate below a rounded-down limit", map[string]any{"expectedHashrate": 433.59, "hashRate_1h": 346.871}, "hashrate", "346.87 GH/s"},
		{"exact hashrate", map[string]any{"hashRate_1h": 1.15, "expectedHashrate": 1.15}, "hashrate", "1.15 GH/s"},
		{"degraded hashrate stays at the printed fail floor", map[string]any{"expectedHashrate": 433.57, "hashRate_1h": 346.857}, "hashrate", "346.85 GH/s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, _ := miner(t, healthInfo(t, tc.changes))
			_, out := execute(t, New(func(string) string { return host }), "health")
			row := ruleRow(t, out, tc.rule)
			if !strings.Contains(row, ","+tc.want+",") {
				t.Fatalf("row %q, want value %q", row, tc.want)
			}
			if tc.name == "degraded hashrate stays at the printed fail floor" && (!strings.Contains(row, "failed below 346.85 GH/s") || strings.Contains(row, "346.86")) {
				t.Fatalf("row %q prints a fail floor the value has not crossed", row)
			}
		})
	}
}
