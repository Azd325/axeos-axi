package app

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/output"
)

const (
	healthExitUnhealthy   = 3
	healthExitDegraded    = 4
	minPerformanceUptimeS = 600
	minHashrateShare      = 0.8
	degradedHashrateShare = 0.9
	maxRejectedShare      = 0.05
	degradedRejectedShare = 0.02
	chipDegradedC         = 70.0
	chipClearC            = 67.0
	regulatorDegradedC    = 90.0
	regulatorClearC       = 87.0
	forcedFanPercent      = 100.0
	healthTooEarly        = "too early to judge"
	hashrateEpsilon       = 1e-9
)

const (
	ruleOK       = "ok"
	ruleFailed   = "failed"
	ruleDegraded = "degraded"
	ruleTooEarly = "too_early"
	ruleUnknown  = "unknown"
)

type ruleResult struct{ name, result, value, limit, reason string }

func (r ruleResult) row() output.Object {
	var reason any
	if r.reason != "" {
		reason = r.reason
	}
	return output.Object{{Name: "rule", Value: r.name}, {Name: "result", Value: r.result}, {Name: "value", Value: r.value}, {Name: "limit", Value: r.limit}, {Name: "reason", Value: reason}}
}

func unknownRule(name, limit, missing string) ruleResult {
	return ruleResult{name, ruleUnknown, "unknown", limit, "the miner did not send " + missing}
}

// The firmware sends power_fault and hardware_fault only while a fault is present,
// so an absent fault field means no fault once the telemetry group is present (uptimeSeconds).
func faultRule(name string, info map[string]any) ruleResult {
	const limit = "no fault"
	if _, ok := number(info, "uptimeSeconds"); !ok {
		return unknownRule(name, limit, "uptimeSeconds, which shows that the miner reports faults")
	}
	switch v := info[name].(type) {
	case nil:
		return ruleResult{name, ruleOK, "none", limit, ""}
	case string:
		if v == "" {
			return ruleResult{name, ruleOK, "none", limit, ""}
		}
		return ruleResult{name, ruleFailed, v, limit, "the miner reports a " + strings.ReplaceAll(name, "_", " ")}
	}
	return ruleResult{name, ruleFailed, "reported", limit, "the miner reports a " + strings.ReplaceAll(name, "_", " ")}
}

func stateRule(name, field, bad, good, reason string, info map[string]any) ruleResult {
	v, ok := flag(info, field).(bool)
	if !ok {
		return unknownRule(name, good, field)
	}
	if v {
		return ruleResult{name, ruleFailed, bad, good, reason}
	}
	return ruleResult{name, ruleOK, good, good, ""}
}

func earlyReason(uptime float64) string {
	return fmt.Sprintf("uptime %.0f s is below %d s; %s", uptime, minPerformanceUptimeS, healthTooEarly)
}

func shareOfExpected(hour, expected float64) float64 {
	return math.Floor(hour*10000/expected) / 100
}

func hashrateRule(info map[string]any) ruleResult {
	const name = "hashrate"
	limit := fmt.Sprintf("degraded below %.0f%% of expected hashrate, failed below %.0f%%", degradedHashrateShare*100, minHashrateShare*100)
	uptime, uptimeOK := number(info, "uptimeSeconds")
	hour, hourOK := number(info, "hashRate_1h")
	expected, expectedOK := number(info, "expectedHashrate")
	switch {
	case !uptimeOK:
		return unknownRule(name, limit, "uptimeSeconds")
	case !hourOK:
		return unknownRule(name, limit, "hashRate_1h")
	case !expectedOK || expected <= 0:
		return unknownRule(name, limit, "a positive expectedHashrate")
	}
	failFloor := expected * minHashrateShare
	warnFloor := expected * degradedHashrateShare
	failed := hour < failFloor-hashrateEpsilon
	degraded := !failed && hour < warnFloor-hashrateEpsilon
	value := fmt.Sprintf("%.2f GH/s", hour)
	shownFail, shownWarn := failFloor, warnFloor
	if failed || degraded {
		value = fmt.Sprintf("%.2f GH/s", math.Floor(hour*100+hashrateEpsilon)/100)
	}
	if failed {
		shownFail = math.Ceil(failFloor*100-hashrateEpsilon) / 100
	}
	if degraded {
		shownWarn = math.Ceil(warnFloor*100-hashrateEpsilon) / 100
		shownFail = math.Floor(failFloor*100+hashrateEpsilon) / 100
	}
	limit = fmt.Sprintf("degraded below %.2f GH/s (%.0f%% of expected %.2f GH/s), failed below %.2f GH/s (%.0f%%)", shownWarn, degradedHashrateShare*100, expected, shownFail, minHashrateShare*100)
	reason := fmt.Sprintf("1h hashrate is %.2f%% of the expected hashrate", shareOfExpected(hour, expected))
	switch {
	case uptime < minPerformanceUptimeS:
		return ruleResult{name, ruleTooEarly, value, limit, earlyReason(uptime)}
	case failed:
		return ruleResult{name, ruleFailed, value, limit, reason}
	case degraded:
		return ruleResult{name, ruleDegraded, value, limit, reason}
	}
	return ruleResult{name, ruleOK, value, limit, ""}
}

func rejectedSharesRule(info map[string]any) ruleResult {
	const name = "rejected_shares"
	limit := fmt.Sprintf("degraded above %.0f%% of all shares, failed above %.0f%%", degradedRejectedShare*100, maxRejectedShare*100)
	uptime, uptimeOK := number(info, "uptimeSeconds")
	accepted, acceptedOK := number(info, "sharesAccepted")
	rejected, rejectedOK := number(info, "sharesRejected")
	switch {
	case !uptimeOK:
		return unknownRule(name, limit, "uptimeSeconds")
	case !acceptedOK:
		return unknownRule(name, limit, "sharesAccepted")
	case !rejectedOK:
		return unknownRule(name, limit, "sharesRejected")
	}
	total := accepted + rejected
	if total == 0 {
		return ruleResult{name, ruleTooEarly, "0 of 0 shares", limit, "no share was submitted yet; " + healthTooEarly}
	}
	percent := math.Ceil(rejected*10000/total) / 100
	value := fmt.Sprintf("%.0f of %.0f shares (%.2f%%)", rejected, total, percent)
	reason := fmt.Sprintf("%.2f%% of all shares are rejected", percent)
	switch {
	case uptime < minPerformanceUptimeS:
		return ruleResult{name, ruleTooEarly, value, limit, earlyReason(uptime)}
	case rejected/total > maxRejectedShare:
		return ruleResult{name, ruleFailed, value, limit, reason}
	case rejected/total > degradedRejectedShare:
		return ruleResult{name, ruleDegraded, value, limit, reason}
	}
	return ruleResult{name, ruleOK, value, limit, ""}
}

func temperatureRule(name, field string, enter, clear float64, info map[string]any) ruleResult {
	limit := fmt.Sprintf("degraded at %.0f C, ok again below %.0f C", enter, clear)
	n, ok := number(info, field)
	if !ok {
		return unknownRule(name, limit, field)
	}
	if n < 0 {
		return ruleResult{name, ruleUnknown, "unknown", limit, field + " is below 0 C"}
	}
	value := fmt.Sprintf("%.1f C", n)
	if n >= enter {
		return ruleResult{name, ruleDegraded, value, limit, fmt.Sprintf("%s is %.1f C", strings.ReplaceAll(name, "_", " "), n)}
	}
	return ruleResult{name, ruleOK, value, limit, ""}
}

func reducedAfterOverheatRule(info map[string]any) ruleResult {
	const name = "reduced_after_overheat"
	const limit = "degraded when the fan is manual at 100% and no earlier frequency is remembered; clears when the fan is automatic or frequency is back at the remembered value; this command stores no frequency, so frequency back is not judged here"
	auto, autoOK := flag(info, "autofanspeed").(bool)
	if !autoOK {
		return unknownRule(name, limit, "autofanspeed")
	}
	speed, speedOK := number(info, "fanspeed")
	if auto {
		value := "automatic"
		if speedOK {
			value = fmt.Sprintf("automatic %.0f%%", speed)
		}
		return ruleResult{name, ruleOK, value, limit, ""}
	}
	if !speedOK {
		return unknownRule(name, limit, "fanspeed")
	}
	value := fmt.Sprintf("manual %.0f%%", speed)
	if speed >= forcedFanPercent-hashrateEpsilon {
		return ruleResult{name, ruleDegraded, value, limit, "the fan is manual at 100% and no earlier frequency is remembered"}
	}
	return ruleResult{name, ruleOK, value, limit, ""}
}

func fanRule(info map[string]any) ruleResult {
	const name, limit = "fan", "above 0 rpm while the miner hashes"
	hashrate, hashOK := number(info, "hashRate")
	fan, fanOK := number(info, "fanrpm")
	switch {
	case !hashOK:
		return unknownRule(name, limit, "hashRate")
	case !fanOK:
		return unknownRule(name, limit, "fanrpm")
	}
	value := fmt.Sprintf("%.0f rpm", fan)
	if hashrate > 0 && fan == 0 {
		return ruleResult{name, ruleFailed, value, limit, fmt.Sprintf("the fan reads 0 rpm while the miner hashes at %.2f GH/s", hashrate)}
	}
	return ruleResult{name, ruleOK, value, limit, ""}
}

func healthRules(info map[string]any) []ruleResult {
	return []ruleResult{
		faultRule("power_fault", info),
		faultRule("hardware_fault", info),
		stateRule("overheat_mode", "overheat_mode", "active", "inactive", "overheat mode is active", info),
		stateRule("mining_paused", "miningPaused", "paused", "running", "mining is paused", info),
		stateRule("fallback_pool", "isUsingFallbackStratum", "fallback pool", "primary pool", "the miner runs on the fallback pool", info),
		hashrateRule(info),
		temperatureRule("chip_temperature", "temp", chipDegradedC, chipClearC, info),
		temperatureRule("regulator_temperature", "vrTemp", regulatorDegradedC, regulatorClearC, info),
		rejectedSharesRule(info),
		fanRule(info),
		reducedAfterOverheatRule(info),
	}
}

func verdict(rules []ruleResult) (string, int) {
	counts := map[string]int{}
	for _, r := range rules {
		counts[r.result]++
	}
	switch {
	case counts[ruleFailed] > 0:
		return "unhealthy", healthExitUnhealthy
	case counts[ruleDegraded] > 0:
		return "degraded", healthExitDegraded
	case counts[ruleUnknown] > 0:
		return "unknown", 1
	}
	return "healthy", 0
}

func health(ctx context.Context, client *axeos.Client, opts options, stdout io.Writer) int {
	info, err := client.Get(ctx, "info")
	if err != nil {
		return failure(stdout, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
	}
	rules := healthRules(info)
	state, exit := verdict(rules)
	rows := make([]any, len(rules))
	var failed, degraded, unknown, early []string
	for i, r := range rules {
		rows[i] = r.row()
		switch r.result {
		case ruleFailed:
			failed = append(failed, r.name)
		case ruleDegraded:
			degraded = append(degraded, r.name)
		case ruleUnknown:
			unknown = append(unknown, r.name)
		case ruleTooEarly:
			early = append(early, r.name)
		}
	}
	fields := output.Object{{Name: "verdict", Value: state}}
	if len(failed) != 0 {
		fields = append(fields, output.Field{Name: "failed", Value: strings.Join(failed, ",")})
	}
	if len(degraded) != 0 {
		fields = append(fields, output.Field{Name: "degraded", Value: strings.Join(degraded, ",")})
	}
	if len(unknown) != 0 {
		fields = append(fields, output.Field{Name: "unknown", Value: strings.Join(unknown, ",")})
	}
	if len(early) != 0 {
		fields = append(fields, output.Field{Name: "too_early", Value: strings.Join(early, ",")})
	}
	fields = append(fields, output.Field{Name: "rules", Value: rows})
	if state != "healthy" {
		fields = append(fields, output.Field{Name: "help", Value: []any{runHint("axeos-axi --host "+shellQuote(opts.host), "for the home view of the miner")}})
	}
	if write(stdout, fields) != 0 {
		return 1
	}
	return exit
}

func healthHelp() output.Object {
	return output.Object{
		{Name: "command", Value: "health"},
		{Name: "description", Value: "Judges one miner by fixed rules; sends exactly one request, GET /api/system/info; prints the verdict and one row for each rule with its result, the value read, the limit used and, for a rule that is not ok, the reason; no other command prints a verdict; the limits are fixed and no flag changes them"},
		{Name: "verdict", Value: "unhealthy when any rule failed, exit 3; degraded when no rule failed and any rule is degraded, exit 4; unknown when no rule failed or is degraded and at least one rule is unknown, exit 1, because a missing value is never read as healthy; healthy otherwise, exit 0, also when a rule is too_early"},
		{Name: "rules", Value: output.Object{
			{Name: "power_fault", Value: "failed when the miner reports a power fault; no limit; the firmware sends the field only during a fault, so a missing field is ok when the miner sends uptimeSeconds"},
			{Name: "hardware_fault", Value: "failed when the miner reports a hardware fault; no limit; same rule for a missing field as power_fault"},
			{Name: "overheat_mode", Value: "failed when overheat mode is active (overheat_mode is 1)"},
			{Name: "mining_paused", Value: "failed when mining is paused (miningPaused is true)"},
			{Name: "fallback_pool", Value: "failed when the miner runs on the fallback pool (isUsingFallbackStratum is 1)"},
			{Name: "hashrate", Value: fmt.Sprintf("degraded when hashRate_1h is below %.0f%% of expectedHashrate, failed when it is below %.0f%%; too_early in the first %d s of uptime; unknown without a positive expectedHashrate", degradedHashrateShare*100, minHashrateShare*100, minPerformanceUptimeS)},
			{Name: "chip_temperature", Value: fmt.Sprintf("degraded when temp is at least %.0f C; ok again below %.0f C for a caller that remembers the previous result; this command applies the enter limit on one read; critical stays overheat_mode", chipDegradedC, chipClearC)},
			{Name: "regulator_temperature", Value: fmt.Sprintf("degraded when vrTemp is at least %.0f C; ok again below %.0f C for a caller that remembers the previous result; this command applies the enter limit on one read; critical stays overheat_mode", regulatorDegradedC, regulatorClearC)},
			{Name: "rejected_shares", Value: fmt.Sprintf("degraded when more than %.0f%% of all shares are rejected, failed when more than %.0f%% are rejected; too_early in the first %d s of uptime and with 0 shares; the firmware resets the counters when it switches to the fallback pool", degradedRejectedShare*100, maxRejectedShare*100, minPerformanceUptimeS)},
			{Name: "fan", Value: "failed when fanrpm is 0 while hashRate is above 0; a second fan is not judged"},
			{Name: "reduced_after_overheat", Value: "degraded when autofanspeed is off and fanspeed is at least 100%, the case with nothing remembered; ok when the fan is automatic, which clears it, or when a manual fan is below 100%; frequency back at a remembered value also clears it, and this command stores no frequency so it does not judge that case"},
		}},
		{Name: "results", Value: "ok, degraded, failed, too_early (not judged yet, the reason names the limit that is not met), unknown (the miner did not send a field the rule needs)"},
		{Name: "exit_codes", Value: "0 healthy, 4 degraded, 3 unhealthy, 1 unknown verdict or a failed read, 2 usage error"},
		{Name: "flags", Value: output.Object{
			{Name: "host", Value: hostFlagHelp},
			{Name: "json", Value: jsonFlagHelp},
			{Name: "help", Value: "--help; no network request"},
			{Name: "version", Value: versionFlagHelp},
		}},
		{Name: "timeout_s", Value: 4},
		{Name: "examples", Value: []any{"axeos-axi health --host 192.0.2.10", "axeos-axi health --host 192.0.2.10 --json", "axeos-axi health --help"}},
	}
}
