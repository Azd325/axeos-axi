package app

import (
	"net/http"
	"strings"
	"testing"
)

// Intent of these tests: the filed goal of the fan write and the write rules of VISION.md.
const fanInfoRead = "GET /api/system/info"

func fanState(auto int, target, minSpeed float64) func(info, asic map[string]any) {
	return func(info, _ map[string]any) {
		info["autofanspeed"], info["temptarget"], info["minFanSpeed"], info["manualFanSpeed"] = auto, target, minSpeed, 100.0
	}
}

func TestFanWithoutConfirmSendsNoWrite(t *testing.T) {
	for _, tc := range []struct {
		name, body, rows, execute, restore string
		args                               []string
	}{
		{"target", "  temptarget: 55\n", "settings[1]{setting,present,new,changes}:\n  temperature_target_c,65,55,true\n", "--target 55", "--target 65", []string{"fan", "--target", "55"}},
		{"all three on an automatic miner", "  autofanspeed: true\n  temptarget: 55\n  minFanSpeed: 30\n", "settings[3]{setting,present,new,changes}:\n  fan_mode,auto,auto,false\n  temperature_target_c,65,55,true\n  fan_min_pct,25,30,true\n", "--auto --target 55 --min-speed 30", "--auto --target 65 --min-speed 25", []string{"fan", "--min-speed=30", "--target", "55", "--auto"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := tuningMiner(t, fanState(1, 65, 25), settingsSaved)
			code, out := execute(t, New(func(string) string { return host }), tc.args...)
			want := "host: \"" + host + "\"\nrequest: PATCH /api/system\nbody:\n" + tc.body + "sent: false\n" + tc.rows +
				"effect: \"the values are active without a restart, and the miner keeps them across a restart; while the miner is overheated, paused or without a pool, the firmware holds its own fan speed\"\n" +
				"execute: \"axeos-axi fan --host '" + host + "' " + tc.execute + " --confirm\"\n" +
				"restore: \"axeos-axi fan --host '" + host + "' " + tc.restore + " --confirm\"\n"
			if code != 0 || out != want {
				t.Fatalf("code=%d\n%s\nwant\n%s", code, out, want)
			}
			if calls() != fanInfoRead {
				t.Fatalf("requests=%s", calls())
			}
		})
	}
}

func TestFanWithConfirmSendsOneWriteWithTheNamedKeys(t *testing.T) {
	for _, tc := range []struct {
		name, write string
		args        []string
	}{
		{"auto", `{"autofanspeed":true}`, []string{"fan", "--auto"}},
		{"lowest accepted values", `{"minFanSpeed":0,"temptarget":35}`, []string{"fan", "--target", "35", "--min-speed", "0"}},
		{"highest accepted values", `{"minFanSpeed":99,"temptarget":66}`, []string{"fan", "--target", "66", "--min-speed", "99"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := tuningMiner(t, fanState(1, 60, 25), settingsSaved)
			code, out := execute(t, New(func(string) string { return host }), append(tc.args, "--confirm")...)
			if code != 0 || !strings.Contains(out, "sent: true\n") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			if calls() != fanInfoRead+",PATCH /api/system "+tc.write {
				t.Fatalf("requests=%s", calls())
			}
		})
	}
}

func TestFanAutoOnAManualMinerStatesThatTheModeIsNotRestored(t *testing.T) {
	for _, tc := range []struct {
		name, restore string
		args          []string
	}{
		{"auto only", "restore: null\n", []string{"fan", "--auto"}},
		{"auto and target", "--target 60 --confirm\"\n", []string{"fan", "--auto", "--target", "55"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := tuningMiner(t, fanState(0, 60, 25), settingsSaved)
			code, out := execute(t, New(func(string) string { return host }), tc.args...)
			if code != 0 || !strings.Contains(out, "fan_mode,manual,auto,true\n") || !strings.Contains(out, tc.restore) ||
				!strings.Contains(out, "this tool cannot set manual fan mode again; the browser UI can; the manual speed before this write is 100 %") {
				t.Fatalf("code=%d\n%s", code, out)
			}
			if calls() != fanInfoRead {
				t.Fatalf("requests=%s", calls())
			}
		})
	}
}

func TestFanRejectsInputBeforeNetwork(t *testing.T) {
	for want, args := range map[string][]string{
		"--target requires a whole number from 35 to 66":                            {"fan", "--target", "67"},
		"--min-speed requires a whole number from 0 to 99":                          {"fan", "--min-speed", "100"},
		"--min-speed requires a value":                                              {"fan", "--min-speed", "-1"},
		"fan requires --auto, --target <C>, --min-speed <percent> or a combination": {"fan"},
		"--target was given more than once":                                         {"fan", "--target", "50", "--target", "51"},
		"unknown flag --auto; it is a flag of `fan` only":                           {"info", "--auto"},
		"unknown flag --target; it is a flag of `fan` only":                         {"tuning", "--target", "50"},
	} {
		host, calls := tuningMiner(t, nil, settingsSaved)
		code, out := execute(t, New(func(string) string { return host }), args...)
		if code != 2 || !strings.Contains(out, want) || calls() != "" {
			t.Errorf("args=%v code=%d requests=%s\n%s", args, code, calls(), out)
		}
	}
	for _, args := range [][]string{{"fan", "--target", "34"}, {"fan", "--target", "60.5"}, {"fan", "--min-speed=-1"}} {
		host, calls := tuningMiner(t, nil, settingsSaved)
		code, out := execute(t, New(func(string) string { return host }), args...)
		if code != 2 || !strings.Contains(out, "requires a whole number from") || calls() != "" {
			t.Errorf("args=%v code=%d requests=%s\n%s", args, code, calls(), out)
		}
	}
}

func TestFanRefusalsSendNoWrite(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		change     func(info, asic map[string]any)
		args       []string
	}{
		{"no mode", "present_value_unknown", func(info, _ map[string]any) { delete(info, "autofanspeed") }, []string{"fan", "--target", "55"}},
		{"no minimum speed", "present_value_unknown", func(info, _ map[string]any) { delete(info, "minFanSpeed") }, []string{"fan", "--min-speed", "30"}},
		{"present target outside the range", "not_reversible", fanState(1, 70, 25), []string{"fan", "--target", "55"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, calls := tuningMiner(t, tc.change, settingsSaved)
			code, out := execute(t, New(func(string) string { return host }), append(tc.args, "--confirm")...)
			if code != 1 || !strings.Contains(out, "code: "+tc.code+"\n") || calls() != fanInfoRead {
				t.Fatalf("code=%d requests=%s\n%s", code, calls(), out)
			}
		})
	}
}

func TestFanSeveralMiners(t *testing.T) {
	manual, manualCalls := tuningMiner(t, fanState(0, 60, 25), settingsSaved)
	auto, autoCalls := tuningMiner(t, fanState(1, 60, 25), settingsSaved)
	code, out := execute(t, New(noHost), "fan", "--auto", "--host", manual, "--host", auto, "--confirm")
	want := "miners[2]{host,fan_mode_present,fan_mode_new,fan_manual_pct_present,result,restore,error}:\n" +
		"  \"" + manual + "\",manual,auto,100,changed,null,null\n" +
		"  \"" + auto + "\",auto,auto,100,changed,\"axeos-axi fan --host '" + auto + "' --auto --confirm\",null\n"
	if code != 0 || !strings.Contains(out, want) || !strings.Contains(out, manual+": this tool cannot set manual fan mode again") {
		t.Fatalf("code=%d\n%s\nwant\n%s", code, out, want)
	}
	write := fanInfoRead + `,PATCH /api/system {"autofanspeed":true}`
	if manualCalls() != write || autoCalls() != write {
		t.Fatalf("requests=%s | %s", manualCalls(), autoCalls())
	}

	good, goodCalls := tuningMiner(t, fanState(1, 60, 25), settingsSaved)
	bad, badCalls := tuningMiner(t, func(info, _ map[string]any) { delete(info, "temptarget") }, settingsSaved)
	code, out = execute(t, New(noHost), "fan", "--target", "55", "--host", good, "--host", bad, "--confirm")
	if code != 1 || !strings.Contains(out, "sent: false\n") || goodCalls() != fanInfoRead || badCalls() != fanInfoRead {
		t.Fatalf("code=%d requests=%s | %s\n%s", code, goodCalls(), badCalls(), out)
	}
}

func TestFanFailedWriteKeepsThePreviousValues(t *testing.T) {
	drop := func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}
	for _, tc := range []struct {
		code   string
		answer http.HandlerFunc
	}{
		{"fan_unconfirmed", drop},
		{"fan_failed", restartAnswer(http.StatusBadRequest, "text/plain", "Wrong API input")},
	} {
		t.Run(tc.code, func(t *testing.T) {
			host, _ := tuningMiner(t, fanState(0, 60, 25), tc.answer)
			code, out := execute(t, New(func(string) string { return host }), "fan", "--auto", "--target", "55", "--confirm")
			if code != 1 || !strings.Contains(out, "code: "+tc.code+"\n") ||
				!strings.Contains(out, "Run `axeos-axi fan --host '"+host+"' --target 60 --confirm` to set the previous values again") ||
				!strings.Contains(out, "this tool cannot set manual fan mode again; the browser UI can; the manual speed before this write is 100 %") {
				t.Fatalf("code=%d\n%s", code, out)
			}
		})
	}
}
