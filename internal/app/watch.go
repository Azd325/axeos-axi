package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/output"
	"github.com/Azd325/axeos-axi/internal/ws"
)

const (
	maxWatchSeconds      = 300
	defaultWatchInterval = 5

	watchUsage = "watch requires --for <seconds>, whole seconds from 1 to 300; usage: axeos-axi watch --for <seconds> [--interval <seconds>]"
)

var (
	watchUnit = time.Second
	// The firmware sends a diff whenever a value changes, and the uptime changes every second, so a long silence
	// means that the values here are old. The AxeOS web interface uses the same 10 seconds.
	watchSilence = 10 * time.Second
)

var watchFields = []string{"hashrate", "temperature", "power_w", "fan", "shares", "overheat", "paused"}

type watchMessage struct {
	text string
	err  error
}

// liveState is the info document of the miner: the first message holds all of it, each later one only what changed.
type liveState map[string]any

var errNotAnUpdate = errors.New("the miner sent a message that is no JSON update")

func (s liveState) apply(text string) error {
	var message struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	// A message of any other shape must not count as heard: old values would then keep printing as current ones.
	if err := json.Unmarshal([]byte(text), &message); err != nil || message.Event != "update" || message.Data == nil {
		return errNotAnUpdate
	}
	maps.Copy(s, message.Data)
	return nil
}

// complete reports whether the full document arrived. A diff can come before it, and a diff never holds
// ASICModel, which does not change.
func (s liveState) complete() bool {
	_, ok := s["ASICModel"]
	return ok
}

func (s liveState) row(opts options, elapsed int) (output.Object, string) {
	view := &minerView{fields: homeView(s), raw: s}
	if len(opts.fields) == 0 {
		opts.fields = watchFields
	}
	selected, unknown := view.selected(opts)
	if unknown != "" {
		return nil, unknown
	}
	return append(output.Object{{Name: "elapsed_s", Value: elapsed}}, selected...), ""
}

func watch(ctx context.Context, client *axeos.Client, opts options, stdout io.Writer) int {
	if opts.interval == 0 {
		opts.interval = defaultWatchInterval
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := client.OpenLiveStream(ctx)
	interrupted := err != nil && ctx.Err() != nil
	if err != nil && !interrupted {
		return watchOpenFailure(stdout, err, opts)
	}
	done := make(chan struct{})
	defer close(done)
	if conn != nil {
		defer func() { _ = conn.Close() }()
	}

	start := time.Now()
	end := start.Add(time.Duration(opts.watchFor) * watchUnit)
	interval := time.Duration(opts.interval) * watchUnit
	if write(stdout, output.Object{{Name: "watch_limit_s", Value: opts.watchFor}, {Name: "interval_s", Value: opts.interval}}) != 0 {
		return 1
	}

	// A read deadline inside a frame would lose its bytes, so one reader runs to the end and the ticks stay out of it.
	messages := make(chan watchMessage)
	var ended string
	if interrupted {
		ended = endInterrupt
	} else {
		go func() {
			for {
				text, err := conn.ReadMessage(ctx, end.Add(watchSilence))
				select {
				case messages <- watchMessage{text, err}:
				case <-done:
					return
				}
				if err != nil {
					return
				}
			}
		}()
	}

	state := liveState{}
	rows := 0
	var next, heard = time.Time{}, start
	var readErr error
	var unknown string
	emit := func(now time.Time) bool {
		row, name := state.row(opts, int(now.Sub(start)/watchUnit))
		if name != "" {
			unknown = name
			return false
		}
		rows++
		return write(stdout, output.Object{{Name: fmt.Sprintf("row_%d", rows), Value: row}}) == 0
	}
	for ended == "" && readErr == nil {
		wake := end
		if silent := heard.Add(watchSilence); silent.Before(wake) {
			wake = silent
		}
		if !next.IsZero() && next.Before(wake) {
			wake = next
		}
		timer := time.NewTimer(time.Until(wake))
		select {
		case <-ctx.Done():
			ended = endInterrupt
		case m := <-messages:
			switch {
			case m.err == nil:
				heard = time.Now()
				readErr = state.apply(m.text)
				if readErr == nil && next.IsZero() && state.complete() {
					// Rows keep to the grid of start + n*interval, however late the first document arrives.
					next = start.Add((heard.Sub(start)/interval + 1) * interval)
					if !emit(heard) {
						ended = "stop"
					}
				}
			case ctx.Err() != nil:
				ended = endInterrupt
			case errors.Is(m.err, ws.ErrClosed):
				ended = endClosed
			default:
				readErr = m.err
			}
		case <-timer.C:
		}
		timer.Stop()
		if ended != "" || readErr != nil {
			break
		}
		now := time.Now()
		switch {
		case now.Sub(heard) >= watchSilence && now.Before(end):
			readErr = errSilent
		case !next.IsZero() && !now.Before(next):
			next = next.Add(interval)
			if !emit(now) {
				ended = "stop"
			}
		}
		if ended == "" && !now.Before(end) {
			ended = endTimeLimit
		}
	}
	if unknown != "" {
		return failure(stdout, 2, "unknown_field", "unknown field "+unknown, runHint("axeos-axi watch --help", "for the help page")+"; valid fields: "+viewNames("")+" (or exact API field names)")
	}
	if ended == "stop" {
		return 1
	}

	summary := output.Object{{Name: "rows", Value: rows}, {Name: "seconds_watched", Value: time.Since(start).Round(100 * time.Millisecond).Seconds()}}
	again := watchAgain(opts)
	if readErr != nil {
		code, message, help := "connection_lost", "the connection to the miner ended without a close frame", "the miner closed the connection without a close frame, for example after a restart; "+runHint(again, "to watch again")
		switch {
		case errors.Is(readErr, errSilent):
			message = fmt.Sprintf("the miner sent no update for %d seconds", int(watchSilence/time.Second))
			help = "check that the miner is on and on the network; " + runHint(again, "to watch again")
		case errors.Is(readErr, errNotAnUpdate), errors.Is(readErr, ws.ErrProtocol), errors.Is(readErr, ws.ErrFrameTooLarge):
			code, message, help = "protocol_error", readErr.Error(), "the miner sent data that is not a valid live stream; "+runHint("axeos-axi --host "+shellQuote(opts.host), "to read the miner once")
		}
		return failureAfter(stdout, summary, 1, code, message, help)
	}
	summary = append(summary, output.Field{Name: "ended", Value: ended})
	if rows == 0 {
		summary = append(summary, output.Field{Name: "state", Value: "0 rows: no full state arrived from the miner"})
	}
	return write(stdout, append(summary, output.Field{Name: "help", Value: []any{runHint("axeos-axi health --host "+shellQuote(opts.host), "for a verdict on the miner state")}}))
}

var errSilent = errors.New("the miner sent no update")

func watchAgain(opts options) string {
	call := "axeos-axi watch --host " + shellQuote(opts.host) + " --for " + strconv.Itoa(opts.watchFor)
	if opts.interval != defaultWatchInterval {
		call += " --interval " + strconv.Itoa(opts.interval)
	}
	if len(opts.fields) != 0 {
		call += " --fields " + strings.Join(opts.fields, ",")
	}
	return call
}

func watchOpenFailure(w io.Writer, err error, opts options) int {
	host := "--host " + shellQuote(opts.host)
	again := watchAgain(opts)
	read := runHint("axeos-axi "+host, "to read the miner once")
	switch {
	case errors.Is(err, axeos.ErrNotFound), errors.Is(err, axeos.ErrRootRedirect):
		return failure(w, 1, "not_supported", "the live stream is not supported by this firmware", runHint("axeos-axi info "+host, "to show the firmware version")+"; "+read)
	case errors.Is(err, axeos.ErrStreamFull):
		return failure(w, 1, "connections_full", err.Error()+"; the web interface shares these places", "close other log streams or AxeOS web pages; "+runHint(again, "to watch again"))
	case errors.Is(err, axeos.ErrAccess):
		return failure(w, 1, "access_refused", err.Error(), "run the command from a host in the private network of the miner")
	case errors.Is(err, axeos.ErrHandshake):
		return failure(w, 1, "handshake_failed", err.Error(), read)
	}
	return failure(w, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
}

func watchHelp() output.Object {
	defaults := strings.Join(slices.Concat([]string{"elapsed_s"}, watchFields), ",")
	return output.Object{
		{Name: "command", Value: "watch"},
		{Name: "description", Value: "Bounded live view of one miner over /api/ws/live; opens one WebSocket and sends no other request; the first output line is watch_limit_s, after saved_host when the saved host is used, then interval_s; row_1 prints when the miner has sent its full state, then one row for each --interval with the latest values, and at the time limit when it falls on the interval, as row_1, row_2 and so on, so the output is valid line by line and as a whole; default columns " + defaults + ", with the values of the home view; --fields replaces the columns after elapsed_s; the last lines are rows, seconds_watched and ended (time_limit, closed_by_miner or interrupted); 0 rows is a definitive result with a state line; Ctrl-C ends with exit code 0; a connection that breaks, or a miner that sends no update for 10 seconds, prints a connection_lost error with exit code 1; data that is not a valid live stream prints a protocol_error with exit code 1; a watch holds 1 of the 10 WebSocket places of the miner, which the web interface and logs --follow share, and the miner answers connections_full when all are taken; firmware without the path answers not_supported"},
		{Name: "flags", Value: output.Object{
			{Name: "host", Value: hostFlagHelp},
			{Name: "for", Value: "--for <seconds>; required; whole seconds from 1 to 300; the command ends by itself after this time"},
			{Name: "interval", Value: "--interval <seconds>; whole seconds from 1 to 300; default 5; how often one row prints"},
			{Name: "fields", Value: "--fields <name,...>; default " + strings.Join(watchFields, ",") + "; replaces the columns after elapsed_s; accepts view fields and exact API field names; fields the firmware sends only on a condition print null when absent"},
			{Name: "json", Value: jsonFlagHelp + "; one JSON object per line: one for the limit and interval, one for each row, and one closing object"},
			{Name: "help", Value: "--help; no network request"},
			{Name: "version", Value: versionFlagHelp},
		}},
		{Name: "view_fields", Value: viewNames("")},
		{Name: "conditional_fields", Value: strings.Join(conditionalInfoFields, ",")},
		{Name: "private_fields", Value: "hostname,stratumUser,fallbackStratumUser,pools,ssid,macAddr print only through --fields"},
		{Name: "examples", Value: []any{"axeos-axi watch --host 192.0.2.10 --for 30", "axeos-axi watch --host 192.0.2.10 --for 60 --interval 2 --fields hashrate,power_w"}},
	}
}
