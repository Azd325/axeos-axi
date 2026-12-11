package app

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/output"
)

const (
	fanRequest = "PATCH /api/system"
	// The fan controller task reads the values from NVS in each cycle (ESP-Miner main/tasks/fan_controller_task.c).
	// It holds its own speed while the miner is overheated, paused or without a pool.
	fanEffect = "the values are active without a restart, and the miner keeps them across a restart; while the miner is overheated, paused or without a pool, the firmware holds its own fan speed"
	fanUsage  = "fan requires --auto, --target <C>, --min-speed <percent> or a combination"
	// This tool has no flag that selects manual mode, so --auto on a manual miner is the one write it cannot reverse.
	fanManualNote = "this tool cannot set manual fan mode again; the browser UI can"
	fanInactive   = "the miner is in manual fan mode; the temperature target and the minimum speed apply only in automatic mode (--auto)"
	fanModeView   = "fan_mode"
	fanManualView = "fan_manual_pct"
)

// The miner reports no list of fan values, so the ranges are those of the settings table
// (temptarget and minFanSpeed in ESP-Miner main/nvs_config.c, v2.15.4 and master).
type fanSetting struct {
	flag, label, view, field string
	min, max                 int
}

var fanSettings = []fanSetting{
	{"--target", "temperature target", "temperature_target_c", "temptarget", 35, 66},
	{"--min-speed", "minimum fan speed", "fan_min_pct", "minFanSpeed", 0, 99},
}

func fanSettingFor(flag string) (fanSetting, bool) {
	for _, s := range fanSettings {
		if s.flag == flag {
			return s, true
		}
	}
	return fanSetting{}, false
}

func (s fanSetting) accepts(n int) bool { return n >= s.min && n <= s.max }

func (s fanSetting) rule() string {
	return "a whole number from " + strconv.Itoa(s.min) + " to " + strconv.Itoa(s.max)
}

func fanArguments(opts options) string {
	var arguments string
	if opts.auto {
		arguments = " --auto"
	}
	for _, s := range fanSettings {
		if value, named := opts.fan[s.flag]; named {
			arguments += " " + s.flag + " " + strconv.Itoa(value)
		}
	}
	return arguments
}

type fanChange struct {
	view         string
	present, new any
}

type fanPlan struct {
	settings map[string]any
	changes  []fanChange
	// previous is empty when no flag of this tool sets a previous value again.
	previous    string
	leaveManual bool
	manualSpeed any
	inactive    bool
}

func (p *fanPlan) restore(host string) any {
	if p.previous == "" {
		return nil
	}
	return "axeos-axi fan --host " + shellQuote(host) + p.previous + " --confirm"
}

func (p *fanPlan) changesAny() bool {
	for _, c := range p.changes {
		if c.present != c.new {
			return true
		}
	}
	return false
}

func fanModeName(auto bool) string {
	if auto {
		return "auto"
	}
	return "manual"
}

func planFan(info map[string]any, opts options, host string) (*fanPlan, *viewFailure) {
	hostArg := shellQuote(host)
	refuse := func(code, message string) (*fanPlan, *viewFailure) {
		return nil, &viewFailure{exit: 1, code: code, message: message, help: runHint("axeos-axi info --host "+hostArg+" --fields version,autofanspeed,temptarget,minFanSpeed", "to show the firmware version and the present values")}
	}
	auto, modeKnown := flag(info, "autofanspeed").(bool)
	if !modeKnown {
		return refuse("present_value_unknown", "the miner reports no present value for the fan mode; the write is refused")
	}
	plan := &fanPlan{settings: map[string]any{}, inactive: !auto && !opts.auto}
	if opts.auto {
		plan.settings["autofanspeed"] = true
		plan.changes = append(plan.changes, fanChange{fanModeView, fanModeName(auto), "auto"})
		if auto {
			plan.previous = " --auto"
		} else {
			plan.leaveManual, plan.manualSpeed = true, info["manualFanSpeed"]
		}
	}
	for _, s := range fanSettings {
		value, named := opts.fan[s.flag]
		if !named {
			continue
		}
		present, ok := number(info, s.field)
		if !ok {
			return refuse("present_value_unknown", "the miner reports no present value for the "+s.label+"; the write is refused")
		}
		if present != float64(int(present)) || !s.accepts(int(present)) {
			return refuse("not_reversible", "the present "+s.label+" "+formatNumber(present)+" is not "+s.rule()+", so this tool cannot set it again; the write is refused")
		}
		plan.settings[s.field] = value
		plan.changes = append(plan.changes, fanChange{s.view, int(present), value})
		plan.previous += " " + s.flag + " " + formatNumber(present)
	}
	return plan, nil
}

func (p *fanPlan) notes() []any {
	var notes []any
	if p.leaveManual {
		note := fanManualNote
		if speed, ok := p.manualSpeed.(float64); ok {
			note += "; the manual speed before this write is " + formatNumber(speed) + " %"
		}
		notes = append(notes, note)
	}
	if p.inactive {
		notes = append(notes, fanInactive)
	}
	return notes
}

func fanVerify(hosts string) string {
	return runHint("axeos-axi info "+hosts+" --fields autofanspeed,temptarget,minFanSpeed,fanspeed", "to show the fan mode, the temperature target, the minimum speed and the present speed")
}

func fan(ctx context.Context, client *axeos.Client, opts options, stdout io.Writer) int {
	hostArg := "--host " + shellQuote(opts.host)
	command := "axeos-axi fan " + hostArg
	info, err := client.Get(ctx, "info")
	if err != nil {
		return failure(stdout, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
	}
	plan, refused := planFan(info, opts, opts.host)
	if refused != nil {
		return failure(stdout, refused.exit, refused.code, refused.message, refused.help)
	}
	var body output.Object
	if opts.auto {
		body = append(body, output.Field{Name: "autofanspeed", Value: true})
	}
	for _, s := range fanSettings {
		if value, named := opts.fan[s.flag]; named {
			body = append(body, output.Field{Name: s.field, Value: value})
		}
	}
	var rows []any
	for _, c := range plan.changes {
		rows = append(rows, output.Object{{Name: "setting", Value: c.view}, {Name: "present", Value: c.present}, {Name: "new", Value: c.new}, {Name: "changes", Value: c.present != c.new}})
	}
	fields := output.Object{{Name: "host", Value: opts.host}, {Name: "request", Value: fanRequest}, {Name: "body", Value: body}}
	notes := plan.notes()
	if !opts.confirm {
		fields = append(fields,
			output.Field{Name: "sent", Value: false},
			output.Field{Name: "settings", Value: rows},
			output.Field{Name: "effect", Value: fanEffect},
			output.Field{Name: "execute", Value: command + fanArguments(opts) + " --confirm"},
			output.Field{Name: "restore", Value: plan.restore(opts.host)},
		)
		if len(notes) != 0 {
			fields = append(fields, output.Field{Name: "notes", Value: notes})
		}
		return write(stdout, fields)
	}
	verify := fanVerify(hostArg)
	// A sent write can be applied without an answer, so each failure after it keeps what the miner had before.
	recovery := verify
	if restore := plan.restore(opts.host); restore != nil {
		recovery += "; " + runHint(restore.(string), "to set the previous values again")
	}
	for _, note := range notes {
		recovery += "; " + note.(string)
	}
	err = client.Patch(ctx, plan.settings)
	switch {
	case errors.Is(err, axeos.ErrNotSent):
		return failure(stdout, 1, "fan_not_sent", err.Error(), connectivityHelp)
	case errors.Is(err, axeos.ErrNoAnswer):
		return failure(stdout, 1, "fan_unconfirmed", err.Error()+"; the change is unconfirmed", recovery+"; read the values before another write")
	case err != nil:
		return failure(stdout, 1, "fan_failed", err.Error()+"; the miner did not confirm the change", recovery)
	}
	help := []any{verify}
	if restore := plan.restore(opts.host); restore != nil {
		help = append(help, runHint(restore.(string), "to set the previous values again"))
	}
	fields = append(fields,
		output.Field{Name: "sent", Value: true},
		output.Field{Name: "settings", Value: rows},
		output.Field{Name: "result", Value: "the miner accepted the request; " + fanEffect},
	)
	if len(notes) != 0 {
		fields = append(fields, output.Field{Name: "notes", Value: notes})
	}
	return write(stdout, append(fields, output.Field{Name: "help", Value: help}))
}

func fanSeveral(opts options) severalWrite {
	var columns []string
	if opts.auto {
		columns = append(columns, fanModeView+"_present", fanModeView+"_new", fanManualView+"_present")
	}
	for _, s := range fanSettings {
		if _, named := opts.fan[s.flag]; named {
			columns = append(columns, s.view+"_present", s.view+"_new")
		}
	}
	return severalWrite{
		request:         fanRequest,
		effect:          "on each miner " + fanEffect,
		arguments:       fanArguments(opts),
		columns:         columns,
		restores:        true,
		previewRestores: true,
		check: func(ctx context.Context, client *axeos.Client, host string) minerWrite {
			info, err := client.Get(ctx, "info")
			if err != nil {
				return minerWrite{refused: readFailed(err, minerReadHelp(err))}
			}
			plan, refused := planFan(info, opts, host)
			if refused != nil {
				return minerWrite{refused: refused}
			}
			miner := minerWrite{
				changes: plan.changesAny(),
				send:    func(ctx context.Context) error { return client.Patch(ctx, plan.settings) },
				restore: plan.restore(host),
				notes:   plan.notes(),
			}
			for _, c := range plan.changes {
				miner.values = append(miner.values, c.present, c.new)
				if c.view == fanModeView {
					miner.values = append(miner.values, info["manualFanSpeed"])
				}
			}
			return miner
		},
		inspect: func(hostArg string) string { return "axeos-axi fan --host " + hostArg + fanArguments(opts) },
		verify:  fanVerify,
	}
}

func fanHelp() output.Object {
	return output.Object{
		{Name: "command", Value: "fan"},
		{Name: "description", Value: "Changes the miner: sets the automatic fan mode, the temperature target, the minimum fan speed or a combination; " + fanEffect + "; after an overheat the firmware leaves the fan in manual mode at 100 %, and --auto sets automatic mode again; each call reads the present values with GET /api/system/info; without --confirm sends no write request and prints the present value and the new value of each named setting, the command that performs the change and in restore the command that sets the previous values again; with --confirm sends exactly one " + fanRequest + " that carries only the named settings, also when a new value equals the present value; the miner reports no list of fan values, so a value outside the range of its flag is a usage error and no request is sent; no flag selects manual mode, so after --auto on a miner in manual mode " + fanManualNote + "; several miners in one call have their own result (see several_miners)"},
		{Name: "flags", Value: output.Object{
			{Name: "host", Value: writeHostsFlagHelp},
			{Name: "auto", Value: "--auto; automatic fan mode (autofanspeed true)"},
			{Name: "target", Value: "--target <C>; temperature target of automatic mode (temptarget), " + fanSettings[0].rule()},
			{Name: "min_speed", Value: "--min-speed <percent>; lowest speed of automatic mode (minFanSpeed), " + fanSettings[1].rule()},
			{Name: "confirm", Value: "--confirm; sends the write request; default sends no write request"},
			{Name: "json", Value: jsonFlagHelp},
			{Name: "help", Value: "--help; no network request"},
			{Name: "version", Value: versionFlagHelp},
		}},
		{Name: "several_miners", Value: severalWritesHelp("fan")},
		{Name: "timeout_s", Value: int(axeos.Timeout / time.Second)},
		{Name: "examples", Value: []any{"axeos-axi fan --host 192.0.2.10 --auto", "axeos-axi fan --host 192.0.2.10 --target 60 --min-speed 30 --confirm", "axeos-axi fan --host 192.0.2.10 --host 192.0.2.11 --auto", "axeos-axi fan --help"}},
	}
}
