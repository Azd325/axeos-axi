package app

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/output"
)

// POST_mining_pause and POST_mining_resume in ESP-Miner main/http_server/http_server.c (from v2.14.0) set one flag
// that the firmware keeps in memory only, so a restart clears it.
type miningWrite struct {
	command, reverse string
	paused           bool
	effect, result   string
}

var miningWrites = []miningWrite{
	{"pause", "resume", true, "the ASIC stops hashing and power drops; a restart resumes mining", "the miner accepted the pause"},
	{"resume", "pause", false, "the ASIC hashes again and power rises", "the miner accepted the resume"},
}

func miningCommand(command string) (miningWrite, bool) {
	for _, m := range miningWrites {
		if m.command == command {
			return m, true
		}
	}
	return miningWrite{}, false
}

func (m miningWrite) request() string { return "POST /api/system/" + m.command }

func miningCommandFor(paused bool) string {
	if paused {
		return "pause"
	}
	return "resume"
}

func miningCall(command, hosts string) string {
	return "axeos-axi " + command + " " + hosts + " --confirm"
}

func miningVerify(hosts string) string {
	return runHint("axeos-axi info "+hosts+" --fields miningPaused", "to show miningPaused")
}

// Only firmware with both paths reports miningPaused, so its absence means that the write would not work.
func (m miningWrite) present(info map[string]any, host string) (bool, *viewFailure) {
	paused, ok := info["miningPaused"].(bool)
	if !ok {
		return false, &viewFailure{exit: 1, code: "not_supported", message: m.command + " is not supported by this firmware", help: runHint("axeos-axi info --host "+shellQuote(host), "to show the firmware version")}
	}
	return paused, nil
}

func mining(ctx context.Context, client *axeos.Client, m miningWrite, opts options, stdout io.Writer) int {
	hostArg := "--host " + shellQuote(opts.host)
	fields := output.Object{{Name: "host", Value: opts.host}, {Name: "request", Value: m.request()}}
	if !opts.confirm {
		info, err := client.Get(ctx, "info")
		if err != nil {
			return failure(stdout, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
		}
		paused, refused := m.present(info, opts.host)
		if refused != nil {
			return failure(stdout, refused.exit, refused.code, refused.message, refused.help)
		}
		return write(stdout, append(fields,
			output.Field{Name: "sent", Value: false},
			output.Field{Name: "mining_paused_present", Value: paused},
			output.Field{Name: "mining_paused_new", Value: m.paused},
			output.Field{Name: "effect", Value: m.effect},
			output.Field{Name: "execute", Value: miningCall(m.command, hostArg)},
			output.Field{Name: "restore", Value: miningCall(miningCommandFor(paused), hostArg)},
		))
	}
	verify := miningVerify(hostArg)
	err := client.Post(ctx, m.command)
	switch {
	case errors.Is(err, axeos.ErrNotSent):
		return failure(stdout, 1, m.command+"_not_sent", err.Error(), connectivityHelp)
	case errors.Is(err, axeos.ErrNoAnswer):
		return failure(stdout, 1, m.command+"_unconfirmed", err.Error()+"; the "+m.command+" is unconfirmed", verify+"; read it before another "+m.command)
	case axeos.PathMissing(err):
		return failure(stdout, 1, "not_supported", m.command+" is not supported by this firmware; "+err.Error(), runHint("axeos-axi info "+hostArg, "to show the firmware version"))
	case err != nil:
		return failure(stdout, 1, m.command+"_failed", err.Error()+"; the miner did not confirm the "+m.command, verify)
	}
	return write(stdout, append(fields,
		output.Field{Name: "sent", Value: true},
		output.Field{Name: "result", Value: m.result + "; " + m.effect},
		output.Field{Name: "help", Value: []any{verify, runHint(miningCall(m.reverse, hostArg), "to reverse it")}},
	))
}

func miningSeveral(m miningWrite) severalWrite {
	return severalWrite{
		request:         m.request(),
		effect:          "on each miner " + m.effect,
		columns:         []string{"mining_paused_present", "mining_paused_new"},
		restores:        true,
		previewRestores: true,
		check: func(ctx context.Context, client *axeos.Client, host string) minerWrite {
			info, err := client.Get(ctx, "info")
			if err != nil {
				return minerWrite{refused: readFailed(err, minerReadHelp(err))}
			}
			paused, refused := m.present(info, host)
			if refused != nil {
				return minerWrite{refused: refused}
			}
			return minerWrite{
				values:  []any{paused, m.paused},
				changes: paused != m.paused,
				send:    func(ctx context.Context) error { return client.Post(ctx, m.command) },
				restore: miningCall(miningCommandFor(paused), "--host "+shellQuote(host)),
			}
		},
		inspect: func(hostArg string) string { return "axeos-axi " + m.command + " --host " + hostArg },
		verify:  miningVerify,
	}
}

func miningHelp(m miningWrite) output.Object {
	prefix := "axeos-axi " + m.command
	return output.Object{
		{Name: "command", Value: m.command},
		{Name: "description", Value: "Changes the miner: " + m.effect + "; the firmware keeps the paused state in memory only, and info reports it as miningPaused; without --confirm sends one GET /api/system/info and no write request, and prints the host, the request, the present and the new value of mining_paused, the effect, the command that performs it and in restore the command that sets the previous state again; with --confirm sends exactly one " + m.request() + ", with no read before or after it; HTTP 200 is success; any other outcome is an error that states whether the request was sent; firmware without the path (older than v2.14.0) answers not_supported; several miners in one call have their own result (see several_miners)"},
		{Name: "flags", Value: output.Object{
			{Name: "host", Value: writeHostsFlagHelp},
			{Name: "confirm", Value: "--confirm; sends the " + m.command + " request; default sends no write request"},
			{Name: "json", Value: jsonFlagHelp},
			{Name: "help", Value: "--help; no network request"},
			{Name: "version", Value: versionFlagHelp},
		}},
		{Name: "several_miners", Value: severalWritesHelp(m.command)},
		{Name: "timeout_s", Value: int(axeos.Timeout / time.Second)},
		{Name: "examples", Value: []any{prefix + " --host 192.0.2.10", prefix + " --host 192.0.2.10 --confirm", prefix + " --host 192.0.2.10 --host 192.0.2.11", prefix + " --help"}},
	}
}
