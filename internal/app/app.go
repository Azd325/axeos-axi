package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/hostfile"
	"github.com/Azd325/axeos-axi/internal/mdns"
	"github.com/Azd325/axeos-axi/internal/output"
	"github.com/Azd325/axeos-axi/internal/release"
)

const (
	connectivityHelp      = "check --host or AXEOS_HOST and local network connectivity"
	savedConnectivityHelp = "check local network connectivity; " + savedHostHelp
	discoverHint          = "Run `axeos-axi discover` to find miners on the local network"
	savedHostHelp         = "Run `axeos-axi host show` to print the saved host; Run `axeos-axi host save <address>` to replace it; Run `axeos-axi host forget` to remove it"
	readConnectivityHelp  = connectivityHelp + "; " + discoverHint
	readStatusHelp        = "the miner answered with an HTTP error status; check that --host or AXEOS_HOST names an AxeOS miner; " + discoverHint
	savedReadHelp         = savedConnectivityHelp + "; " + discoverHint
	savedReadStatusHelp   = "the miner answered with an HTTP error status; check that the saved host is an AxeOS miner; " + savedHostHelp + "; " + discoverHint
	universalFlags        = "--json, --help, -v, -V, --version"
	jsonFlagHelp          = "--json; prints the result as one JSON document with the same fields, values and help lines; errors as one JSON object with code, message and help; the exit code is unchanged"
	versionFlagHelp       = "-v, -V, --version; bare version, or with --json one object {\"version\":\"...\"}; no network request"
	hostFlagHelp          = hostOrderHelp + "; one miner; HTTP unless a scheme is supplied"
	writeHostsFlagHelp    = hostOrderHelp + "; HTTP unless a scheme is supplied; repeat --host to change several miners in one call (see several_miners); AXEOS_HOST and the saved host name one miner"
	hostsFlagHelp         = hostOrderHelp + "; HTTP unless a scheme is supplied; repeat --host to read several miners in one call (see several_miners); AXEOS_HOST and the saved host name one miner"
	severalHelp           = "with --host given more than once: prints count, failed and miners, a table with one row per miner in the order of the flags; the default columns are host, two key values and error; --fields replaces the data columns; a value the miner does not send is null; a miner that fails has its row with the error code (miner_read_failed, not_supported, invalid_statistics) in error and null in the value columns, and the other miners still print; exit code 1 when any miner failed, 2 for a usage error; the miners are read at the same time, each with the timeout below, and each gets the requests of a single-host call; the same host twice is a usage error and no request is sent; accepted by the home view, info, asic without --chips, stats without --samples and --columns, and firmware; scoreboard, wifi-scan, logs, watch and health take one miner; restart, tuning, fan, pool, pause and resume accept several miners with the rules of a write (axeos-axi restart --help, axeos-axi tuning --help, axeos-axi fan --help, axeos-axi pool --help, axeos-axi pause --help, axeos-axi resume --help)"
)

var commandNames = []string{"info", "asic", "stats", "firmware", "scoreboard", "wifi-scan", "logs", "health", "discover", "watch", "restart", "tuning", "fan", "pool", "pause", "resume", "host", "skill", "setup", "session"}

func isWrite(command string) bool {
	_, isMining := miningCommand(command)
	return isMining || command == "restart" || command == "tuning" || command == "fan" || command == "pool"
}

func commands() string { return strings.Join(commandNames, ", ") }

func validFlags(command string) string {
	switch command {
	case "setup":
		return "--agent, " + universalFlags
	case "session":
		return universalFlags
	case "skill":
		return "--path, " + universalFlags
	case "host":
		return universalFlags
	case "discover":
		return "--timeout, --fields, " + universalFlags
	case "stats":
		return "--host, --fields, --samples, --columns, " + universalFlags
	case "logs":
		return "--host, --lines, --follow, --show-private, " + universalFlags
	case "watch":
		return "--host, --for, --interval, --fields, " + universalFlags
	case "health":
		return "--host, " + universalFlags
	case "wifi-scan":
		return "--host, --fields, --experimental, " + universalFlags
	case "restart", "pause", "resume":
		return "--host, --confirm, " + universalFlags
	case "firmware":
		return "--host, --fields, --check-release, " + universalFlags
	case "asic":
		return "--host, --fields, --chips, " + universalFlags
	case "tuning":
		return "--host, --frequency, --core-voltage, --confirm, " + universalFlags
	case "fan":
		return "--host, --auto, --target, --min-speed, --confirm, " + universalFlags
	case "pool":
		return "--host, --url, --port, --user, --fallback-url, --fallback-port, --fallback-user, --show-user, --confirm, " + universalFlags
	}
	return "--host, --fields, " + universalFlags
}

type Browser interface {
	Browse(ctx context.Context, service string, wait time.Duration) ([]mdns.Service, error)
}

type App struct {
	getenv  func(string) string
	Version string
	Browser Browser

	homeDir        func() (string, error)
	executable     func() (string, error)
	lookPath       func(string) (string, error)
	sessionTimeout time.Duration

	releaseURL string
}

func New(getenv func(string) string) *App {
	return &App{getenv: getenv, Version: "dev", Browser: mdns.Multicast{}, homeDir: os.UserHomeDir, executable: os.Executable, lookPath: exec.LookPath, sessionTimeout: defaultSessionTimeout}
}

type options struct {
	command, host, action  string
	agent                  string
	address                string
	hosts                  []string
	path                   string
	timeout, lines, follow int
	watchFor, interval     int
	samples                int
	columns                []string
	fields                 []string
	tuning                 map[string]int
	fan                    map[string]int
	auto                   bool
	pool                   map[string]any
	help, version, confirm bool
	showUser, showPrivate  bool
	checkRelease           bool
	experimental           bool
	chips                  bool
	json                   bool
}

// The command may follow its flags, so parsing continues after the first error
// to report the valid flags of the right command.
func parse(args []string) (options, error) {
	opts := options{timeout: defaultDiscoverTimeout, tuning: map[string]int{}, fan: map[string]int{}, pool: map[string]any{}}
	var first error
	fail := func(format string, a ...any) {
		if first == nil {
			first = fmt.Errorf(format, a...)
		}
	}
	hostSet, timeoutSet, fieldsSet, linesSet, followSet, pathSet, samplesSet, columnsSet, agentSet, forSet, intervalSet := false, false, false, false, false, false, false, false, false, false, false
	var seen []string
	var tuningFlags, fanFlags, poolFlags []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, value, assigned := strings.Cut(arg, "=")
		switch flag {
		case "--host", "--fields", "--timeout", "--lines", "--follow", "--for", "--interval", "--samples", "--columns", "--frequency", "--core-voltage", "--target", "--min-speed", "--url", "--port", "--user", "--fallback-url", "--fallback-port", "--fallback-user", "--path", "--agent":
			if slices.Contains(tuningFlags, flag) || slices.Contains(fanFlags, flag) || slices.Contains(poolFlags, flag) {
				fail("%s was given more than once", flag)
			}
			if isTuningFlag(flag) {
				tuningFlags = append(tuningFlags, flag)
			}
			fanValue, isFanFlag := fanSettingFor(flag)
			if isFanFlag {
				fanFlags = append(fanFlags, flag)
			}
			poolField, isPoolFlag := poolFlagField(flag)
			if isPoolFlag {
				poolFlags = append(poolFlags, flag)
			}
			if flag == "--path" && pathSet {
				fail("--path was given more than once")
			}
			if flag == "--agent" && agentSet {
				fail("--agent was given more than once")
			}
			agentSet = agentSet || flag == "--agent"
			hostSet = hostSet || flag == "--host"
			pathSet = pathSet || flag == "--path"
			seen = append(seen, flag)
			if (flag == "--timeout" && timeoutSet) || (flag == "--fields" && fieldsSet) || (flag == "--lines" && linesSet) {
				fail("%s was given more than once", flag)
			}
			timeoutSet = timeoutSet || flag == "--timeout"
			fieldsSet = fieldsSet || flag == "--fields"
			linesSet = linesSet || flag == "--lines"
			if (flag == "--samples" && samplesSet) || (flag == "--columns" && columnsSet) || (flag == "--follow" && followSet) {
				fail("%s was given more than once", flag)
			}
			samplesSet = samplesSet || flag == "--samples"
			if (flag == "--for" && forSet) || (flag == "--interval" && intervalSet) {
				fail("%s was given more than once", flag)
			}
			forSet = forSet || flag == "--for"
			intervalSet = intervalSet || flag == "--interval"
			followSet = followSet || flag == "--follow"
			columnsSet = columnsSet || flag == "--columns"
			if !assigned {
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
					fail("%s requires a value", flag)
					continue
				}
				i++
				value = args[i]
			}
			if strings.TrimSpace(value) == "" {
				fail("%s requires a non-empty value", flag)
				continue
			}
			if isPoolFlag {
				parsed, accepted := poolFlagValue(poolField, value)
				if !accepted {
					fail("%s requires %s", flag, poolValueRules[poolField])
					continue
				}
				opts.pool[flag] = parsed
				continue
			}
			if isFanFlag {
				number, err := strconv.Atoi(value)
				if err != nil || !fanValue.accepts(number) {
					fail("%s requires %s", flag, fanValue.rule())
					continue
				}
				opts.fan[flag] = number
				continue
			}
			switch flag {
			case "--agent":
				if value != "all" && !slices.Contains(setupAgentIDs, value) {
					fail("--agent requires claude, codex, opencode, or all")
					continue
				}
				opts.agent = value
			case "--path":
				opts.path = value
			case "--host":
				opts.hosts = append(opts.hosts, value)
			case "--timeout":
				seconds, err := strconv.Atoi(value)
				if err != nil || seconds < 1 || seconds > maxDiscoverTimeout {
					fail("--timeout requires whole seconds from 1 to %d", maxDiscoverTimeout)
					continue
				}
				opts.timeout = seconds
			case "--frequency", "--core-voltage":
				number := tuningDefault
				if value != tuningDefaultWord {
					var err error
					number, err = strconv.Atoi(value)
					if err != nil || number < 1 {
						fail("%s requires a whole number from 1, or %s", flag, tuningDefaultWord)
						continue
					}
				}
				opts.tuning[flag] = number
			case "--lines":
				opts.lines = allLogLines
				if value != "all" {
					count, err := strconv.Atoi(value)
					if err != nil || count < 1 {
						fail("--lines requires a whole number from 1, or all")
						continue
					}
					opts.lines = count
				}
			case "--follow":
				seconds, err := strconv.Atoi(value)
				if err != nil || seconds < 1 || seconds > maxFollowSeconds {
					fail("--follow requires whole seconds from 1 to %d; %d seconds is the largest time limit", maxFollowSeconds, maxFollowSeconds)
					continue
				}
				opts.follow = seconds
			case "--for", "--interval":
				seconds, err := strconv.Atoi(value)
				if err != nil || seconds < 1 || seconds > maxWatchSeconds {
					fail("%s requires whole seconds from 1 to %d", flag, maxWatchSeconds)
					continue
				}
				if flag == "--for" {
					opts.watchFor = seconds
				} else {
					opts.interval = seconds
				}
			case "--samples":
				opts.samples = allSamples
				if value != "all" {
					count, err := strconv.Atoi(value)
					if err != nil || count < 1 {
						fail("--samples requires a whole number from 1, or all")
						continue
					}
					opts.samples = count
				}
			case "--columns":
				opts.columns = strings.Split(value, ",")
				seen := map[string]bool{}
				for j, name := range opts.columns {
					name = strings.TrimSpace(name)
					if !slices.Contains(axeos.StatisticsColumns, name) || seen[name] {
						fail("--columns requires unique comma-separated names from: %s", strings.Join(axeos.StatisticsColumns, ","))
						break
					}
					seen[name] = true
					opts.columns[j] = name
				}
			default:
				opts.fields = strings.Split(value, ",")
				seen := map[string]bool{}
				for j, field := range opts.fields {
					field = strings.TrimSpace(field)
					if field == "" || seen[field] {
						fail("--fields requires unique non-empty comma-separated field names")
						break
					}
					seen[field] = true
					opts.fields[j] = field
				}
			}
		case "--help", "-v", "-V", "--version", "--json", "--confirm", "--show-user", "--show-private", "--check-release", "--experimental", "--chips", "--auto":
			if assigned {
				opts.json = opts.json || flag == "--json"
				fail("%s does not accept a value", flag)
				continue
			}
			if flag != "--help" && flag != "--json" && flag != "-v" && flag != "-V" && flag != "--version" {
				seen = append(seen, flag)
			}
			switch flag {
			case "--help":
				opts.help = true
			case "--json":
				opts.json = true
			case "--confirm":
				opts.confirm = true
			case "--show-user":
				opts.showUser = true
			case "--show-private":
				opts.showPrivate = true
			case "--check-release":
				opts.checkRelease = true
			case "--experimental":
				opts.experimental = true
			case "--chips":
				opts.chips = true
			case "--auto":
				opts.auto = true
			default:
				opts.version = true
			}
		default:
			if strings.HasPrefix(arg, "-") {
				fail("unknown flag %s", flag)
				continue
			}
			if opts.command == "setup" && opts.action == "" && slices.Contains(setupActions, arg) {
				opts.action = arg
				continue
			}
			if opts.command == "session" && opts.action == "" && arg == "dashboard" {
				opts.action = arg
				continue
			}
			if opts.command == "setup" && opts.action == "" && !slices.Contains(commandNames, arg) {
				fail("unknown action %s for `setup`; valid actions: install, check, uninstall", arg)
				continue
			}
			if opts.command == "session" && opts.action == "" && !slices.Contains(commandNames, arg) {
				fail("unknown action %s for `session`; valid action: dashboard", arg)
				continue
			}
			if opts.command == "skill" && opts.action == "" && arg == "install" {
				opts.action = arg
				continue
			}
			if opts.command == "skill" && opts.action == "" && !slices.Contains(commandNames, arg) {
				fail("unknown action %s for `skill`; valid action: install", arg)
				continue
			}
			if opts.command == "host" && opts.action == "" && slices.Contains(hostActions, arg) {
				opts.action = arg
				continue
			}
			if opts.command == "host" && opts.action == "save" && opts.address == "" {
				opts.address = arg
				continue
			}
			if opts.command == "host" {
				fail("unknown argument %s for `host`; %s", arg, hostUsage)
				continue
			}
			if opts.command != "" || !slices.Contains(commandNames, arg) {
				fail("unknown command or argument %s; valid commands: %s", arg, commands())
				continue
			}
			opts.command = arg
		}
	}
	if opts.experimental && opts.command != "wifi-scan" && first == nil {
		return opts, errors.New("unknown flag --experimental; it is a flag of `wifi-scan` only")
	}
	if opts.checkRelease && opts.command != "firmware" && first == nil {
		return opts, errors.New("unknown flag --check-release; it is a flag of `firmware` only")
	}
	if opts.chips && opts.command != "asic" && first == nil {
		return opts, errors.New("unknown flag --chips; it is a flag of `asic` only")
	}
	if len(opts.hosts) > 1 {
		if first != nil {
			return opts, first
		}
		if opts.checkRelease {
			return opts, errors.New("--check-release takes one miner; --host was given more than once, and the comparison for several miners is not available")
		}
		if opts.chips {
			return opts, errors.New("--host was given more than once; `asic --chips` takes one miner")
		}
		if err := severalHostsError(opts, samplesSet || columnsSet); err != nil {
			return opts, err
		}
	}
	if opts.command == "host" {
		return parseHostCommand(opts, seen, first)
	}
	if opts.command == "skill" {
		for _, flag := range seen {
			if flag != "--path" {
				return opts, errors.New("unknown flag " + flag + " for `skill`; it takes --path only")
			}
		}
		if first == nil && opts.action == "" && !opts.help && !opts.version {
			return opts, errors.New(skillUsage)
		}
		return opts, first
	}
	if opts.command == "setup" || opts.command == "session" {
		for _, flag := range seen {
			if flag != "--agent" || opts.command == "session" {
				return opts, errors.New("unknown flag " + flag + " for `" + opts.command + "`; " + map[string]string{"setup": "it takes --agent only", "session": "it takes no flag"}[opts.command])
			}
		}
		if first == nil && !opts.help && !opts.version {
			if opts.command == "session" && opts.action == "" {
				return opts, errors.New(sessionUsage)
			}
			if opts.command == "setup" && (opts.action == "" || opts.agent == "") {
				return opts, errors.New(setupUsage)
			}
		}
		return opts, first
	}
	if agentSet {
		return opts, errors.New("unknown flag --agent; it is a flag of `setup` only")
	}
	if pathSet {
		return opts, errors.New("unknown flag --path; it is a flag of `skill install` only")
	}
	if opts.command == "discover" && hostSet {
		return opts, errors.New("unknown flag --host for `discover`; it browses the local network")
	}
	if opts.command != "discover" && timeoutSet {
		return opts, errors.New("unknown flag --timeout; it is a flag of `discover` only")
	}
	if opts.command != "logs" && linesSet {
		return opts, errors.New("unknown flag --lines; it is a flag of `logs` only")
	}
	if opts.command != "logs" && followSet {
		return opts, errors.New("unknown flag --follow; it is a flag of `logs` only")
	}
	if opts.command == "logs" && followSet && linesSet {
		return opts, errors.New("--follow cannot be combined with --lines; --follow prints only the lines that arrive while it runs, --lines prints the lines in the log buffer")
	}
	if opts.command != "watch" && (forSet || intervalSet) {
		flag := "--for"
		if !forSet {
			flag = "--interval"
		}
		return opts, errors.New("unknown flag " + flag + "; it is a flag of `watch` only")
	}
	if first == nil && opts.command == "watch" && !forSet && !opts.help && !opts.version {
		return opts, errors.New(watchUsage)
	}
	if opts.command != "stats" && (samplesSet || columnsSet) {
		flag := "--samples"
		if !samplesSet {
			flag = "--columns"
		}
		return opts, errors.New("unknown flag " + flag + "; it is a flag of `stats` only")
	}
	if fieldsSet && (samplesSet || columnsSet) {
		return opts, errors.New("--fields cannot be combined with --samples or --columns; they print a table of samples")
	}
	if opts.checkRelease && fieldsSet {
		return opts, errors.New("--fields cannot be combined with --check-release; it prints a fixed result")
	}
	if columnsSet && !samplesSet {
		opts.samples = 1
	}
	if opts.command != "logs" && opts.showPrivate {
		return opts, errors.New("unknown flag --show-private; it is a flag of `logs` only")
	}
	if opts.command == "logs" && opts.showPrivate && !linesSet && !followSet && !opts.help && !opts.version {
		return opts, errors.New("--show-private is valid only together with --lines or --follow; without them the command prints no log line")
	}
	if opts.command == "logs" && fieldsSet {
		return opts, errors.New("unknown flag --fields for `logs`; it prints whole log lines")
	}
	writes := isWrite(opts.command)
	if !writes && opts.confirm {
		return opts, errors.New("unknown flag --confirm; it is a flag of `restart`, `tuning`, `fan`, `pool`, `pause` and `resume` only")
	}
	if (writes || opts.command == "health") && fieldsSet {
		return opts, errors.New("unknown flag --fields for `" + opts.command + "`; it prints a fixed result")
	}
	if opts.command != "fan" && (len(fanFlags) != 0 || opts.auto) {
		name := "--auto"
		if len(fanFlags) != 0 {
			name = fanFlags[0]
		}
		return opts, errors.New("unknown flag " + name + "; it is a flag of `fan` only")
	}
	if first == nil && opts.command == "fan" && len(fanFlags) == 0 && !opts.auto && !opts.help && !opts.version {
		return opts, errors.New(fanUsage)
	}
	if opts.command != "tuning" && len(tuningFlags) != 0 {
		return opts, errors.New("unknown flag " + tuningFlags[0] + "; it is a flag of `tuning` only")
	}
	if first == nil && opts.command == "tuning" && len(tuningFlags) == 0 && !opts.help && !opts.version {
		return opts, errors.New(tuningUsage)
	}
	if opts.command != "pool" && len(poolFlags) != 0 {
		return opts, errors.New("unknown flag " + poolFlags[0] + "; it is a flag of `pool` only")
	}
	if opts.command != "pool" && opts.showUser {
		return opts, errors.New("unknown flag --show-user; it is a flag of `pool` only")
	}
	if first == nil && opts.command == "pool" && len(poolFlags) == 0 && !opts.help && !opts.version {
		return opts, errors.New(poolUsage)
	}
	if first == nil && opts.confirm && !opts.showUser && !opts.help && !opts.version {
		for _, flag := range poolFlags {
			if field, _ := poolFlagField(flag); field == "stratumUser" {
				return opts, errors.New(flag + poolUserUsage)
			}
		}
	}
	return opts, first
}

func write(w io.Writer, fields output.Object) int {
	if saved, ok := w.(*savedHostWriter); ok {
		w, fields = saved.Writer, saved.state(fields)
	}
	if err := output.Write(w, fields); err != nil {
		return 1
	}
	return 0
}

func failure(w io.Writer, exit int, code, message, help string) int {
	return failureAfter(w, nil, exit, code, message, help)
}

func failureAfter(w io.Writer, lead output.Object, exit int, code, message, help string) int {
	if _, ok := w.(*savedHostWriter); ok {
		switch help {
		case connectivityHelp:
			help = savedConnectivityHelp
		case readConnectivityHelp:
			help = savedReadHelp
		case readStatusHelp:
			help = savedReadStatusHelp
		}
	}
	if write(w, append(lead, output.Object{{Name: "error", Value: output.Object{{Name: "code", Value: code}, {Name: "message", Value: message}}}, {Name: "help", Value: help}}...)) != 0 {
		return 1
	}
	return exit
}

func invalidHostHelp(opts options, refused int) string {
	const placeholder = "192.0.2.10"
	call := "axeos-axi"
	if opts.command != "" {
		call += " " + opts.command
	}
	for i, host := range opts.hosts {
		switch i {
		case refused:
			call += " --host " + placeholder
		default:
			if _, err := axeos.New(host); err == nil {
				call += " --host " + shellQuote(host)
			}
		}
	}
	call += tuningArguments(opts)
	call += fanArguments(opts)
	poolSettings, _ := poolSettingArguments(opts)
	call += poolSettings
	switch {
	case opts.lines == allLogLines:
		call += " --lines all"
	case opts.lines != 0:
		call += " --lines " + strconv.Itoa(opts.lines)
	}
	if opts.follow != 0 {
		call += " --follow " + strconv.Itoa(opts.follow)
	}
	if opts.watchFor != 0 {
		call += " --for " + strconv.Itoa(opts.watchFor)
	}
	if opts.interval != 0 {
		call += " --interval " + strconv.Itoa(opts.interval)
	}
	switch {
	case opts.samples == allSamples:
		call += " --samples all"
	case opts.samples != 0:
		call += " --samples " + strconv.Itoa(opts.samples)
	}
	if len(opts.columns) != 0 {
		call += " --columns " + strings.Join(opts.columns, ",")
	}
	if len(opts.fields) != 0 {
		call += " --fields " + strings.Join(opts.fields, ",")
	}
	for _, flag := range []struct {
		set  bool
		name string
	}{{opts.chips, "--chips"}, {opts.experimental, "--experimental"}, {opts.checkRelease, "--check-release"}, {opts.showPrivate, "--show-private"}, {opts.showUser, "--show-user"}, {opts.confirm, "--confirm"}} {
		if flag.set {
			call += " " + flag.name
		}
	}
	return "Run `" + call + "`"
}

func answeredWithStatus(err error) bool {
	var status *axeos.StatusError
	return errors.As(err, &status) || errors.Is(err, axeos.ErrNotFound) || errors.Is(err, axeos.ErrRootRedirect)
}

func minerReadHelp(err error) string {
	if answeredWithStatus(err) {
		return readStatusHelp
	}
	return readConnectivityHelp
}

func optionalReadFailure(w io.Writer, err error, subject, host string) int {
	if errors.Is(err, axeos.ErrNotFound) || errors.Is(err, axeos.ErrRootRedirect) {
		return failure(w, 1, "not_supported", subject+" is not supported by this firmware", runHint("axeos-axi info --host "+shellQuote(host), "to show the firmware version"))
	}
	return failure(w, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
}

func (a *App) Run(ctx context.Context, args []string, stdout io.Writer) int {
	opts, err := parse(args)
	if opts.json {
		stdout = output.JSON(stdout)
	}
	if err != nil {
		return failure(stdout, 2, "usage", err.Error(), "valid flags: "+validFlags(opts.command)+"; commands: "+commands())
	}
	if opts.version {
		if opts.json {
			return write(stdout, output.Object{{Name: "version", Value: a.Version}})
		}
		if _, err := fmt.Fprintln(stdout, a.Version); err != nil {
			return 1
		}
		return 0
	}
	if opts.help {
		return write(stdout, help(opts.command))
	}
	if opts.command == "skill" {
		return installSkill(opts, stdout)
	}
	if opts.command == "setup" {
		return a.setup(opts, stdout)
	}
	if opts.command == "session" {
		return a.session(ctx, opts, stdout)
	}
	if opts.command == "discover" {
		return a.discover(ctx, opts, stdout)
	}
	if opts.command == "host" {
		return hostCommand(ctx, opts, stdout)
	}
	if len(opts.hosts) == 0 {
		if host := a.getenv("AXEOS_HOST"); host != "" {
			opts.hosts = []string{host}
		}
	}
	if len(opts.hosts) == 0 {
		var lead output.Object
		if opts.command == "" {
			lead = identity()
		}
		var saved string
		if path, err := hostfile.Path(); err == nil {
			if saved, err = hostfile.Read(path); err != nil {
				return savedHostFailure(stdout, lead, path, err)
			}
		}
		if saved == "" {
			return failureAfter(stdout, lead, 2, "host_required", "set --host <address> or AXEOS_HOST", "Run `axeos-axi discover` to find miners on the local network; Run `axeos-axi --host <address>` to read one miner; Run `axeos-axi host save <address>` to save a default host")
		}
		opts.hosts = []string{saved}
		stdout = &savedHostWriter{Writer: stdout, host: saved}
	}
	clients := make([]*axeos.Client, len(opts.hosts))
	for i, host := range opts.hosts {
		client, err := axeos.New(host)
		if err != nil {
			return failure(stdout, 2, "invalid_host", err.Error(), invalidHostHelp(opts, i))
		}
		for j := range i {
			if clients[j].Base() == client.Base() {
				return failure(stdout, 2, "usage", "--host names "+client.Base()+" more than once; "+opts.hosts[j]+" and "+host+" are the same miner", "valid flags: "+validFlags(opts.command)+"; commands: "+commands())
			}
		}
		clients[i] = client
	}
	if len(clients) > 1 {
		if isWrite(opts.command) {
			return writeMiners(ctx, clients, opts, stdout)
		}
		return readMiners(ctx, clients, opts, stdout)
	}
	opts.host = opts.hosts[0]
	client := clients[0]
	if opts.chips {
		return asicChips(ctx, client, opts, stdout)
	}
	if opts.command == "scoreboard" {
		return scoreboard(ctx, client, opts, stdout)
	}
	if opts.command == "wifi-scan" {
		return wifiScan(ctx, client, opts, stdout)
	}
	if opts.command == "logs" && opts.follow != 0 {
		return follow(ctx, client, opts, stdout)
	}
	if opts.command == "logs" {
		return logs(ctx, client, opts, stdout)
	}
	if opts.command == "watch" {
		return watch(ctx, client, opts, stdout)
	}
	if opts.command == "health" {
		return health(ctx, client, opts, stdout)
	}
	if opts.command == "restart" {
		return restart(ctx, client, opts, stdout)
	}
	if m, ok := miningCommand(opts.command); ok {
		return mining(ctx, client, m, opts, stdout)
	}
	if opts.command == "tuning" {
		return tuning(ctx, client, opts, stdout)
	}
	if opts.command == "fan" {
		return fan(ctx, client, opts, stdout)
	}
	if opts.command == "pool" {
		return pool(ctx, client, opts, stdout)
	}
	if opts.checkRelease {
		return a.checkRelease(ctx, client, opts, stdout)
	}
	view, readErr := readView(ctx, client, opts.host, opts)
	if readErr != nil {
		return failure(stdout, readErr.exit, readErr.code, readErr.message, readErr.help)
	}
	fields, unknown := view.selected(opts)
	if unknown != "" {
		return failure(stdout, 2, "unknown_field", "unknown field "+unknown, runHint(strings.TrimSpace("axeos-axi "+opts.command)+" --help", "for the help page")+"; valid fields: "+viewNames(opts.command)+" (or exact API field names)")
	}
	if opts.command == "" {
		fields = append(identity(), fields...)
	}
	if opts.command == "" && len(opts.fields) == 0 {
		// Carry the selected host into commands so --host-only invocations remain actionable.
		hostArg := shellQuote(opts.host)
		fields = append(fields, output.Field{Name: "help", Value: []any{
			runHint("axeos-axi health --host "+hostArg, "for a verdict on the miner state"),
			runHint("axeos-axi info --host "+hostArg, "for system and network detail"),
			runHint("axeos-axi discover", "to find AxeOS miners on the local network"),
			runHint("axeos-axi --help", "for all commands"),
		}})
	}
	return write(stdout, fields)
}

func identity() output.Object {
	bin, err := os.Executable()
	if err != nil {
		bin = "axeos-axi"
	}
	return output.Object{{Name: "bin", Value: tildePath(bin)}, {Name: "description", Value: "Read and operate an AxeOS Bitcoin miner from a predictable command line"}}
}

func fieldsHelp(command string) string {
	text := "--fields <name,...>; default compact view; replaces data fields; accepts view fields and exact API field names"
	if readsInfoFields(command) {
		text += "; " + conditionalFieldsHelp
	}
	return text
}

func runHint(command, reason string) string { return "Run `" + command + "` " + reason }

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

func help(command string) output.Object {
	if command == "skill" {
		return skillHelp()
	}
	if command == "setup" {
		return setupHelp()
	}
	if command == "session" {
		return sessionHelp()
	}
	if command == "discover" {
		return discoverHelp()
	}
	if command == "host" {
		return hostHelp()
	}
	if command == "logs" {
		return logsHelp()
	}
	if command == "watch" {
		return watchHelp()
	}
	if command == "health" {
		return healthHelp()
	}
	if command == "wifi-scan" {
		return wifiScanHelp()
	}
	if command == "restart" {
		return restartHelp()
	}
	if m, ok := miningCommand(command); ok {
		return miningHelp(m)
	}
	if command == "tuning" {
		return tuningHelp()
	}
	if command == "fan" {
		return fanHelp()
	}
	if command == "pool" {
		return poolHelp()
	}
	label := command
	if label == "" {
		label = "home"
	}
	hostHelp := hostFlagHelp
	several := slices.Contains([]string{"", "info", "asic", "stats", "firmware"}, command)
	if several {
		hostHelp = hostsFlagHelp
	}
	descriptions := map[string]string{"home": "Live mining health", "info": "System and network detail", "asic": "ASIC hardware and current tuning", "stats": "Recorded sample count and latest sample; disabled logging is an explicit empty state; --samples and --columns print recorded samples, oldest first and newest last, as a table of the timestamp and the named columns, with sample_count and shown_samples; --columns alone prints the newest sample; --samples alone prints the default columns", "firmware": "Running firmware image and its SHA-256, comparable to sha256sum of the release esp-miner.bin; no AxeOS release up to v2.15.4 has the checksum path, and those releases answer not_supported; --check-release compares the miner firmware version with the newest GitHub release and works without the checksum path", "scoreboard": "Best-difficulty shares, highest first, at most 20; default columns " + strings.Join(scoreboardDefaults, ",") + "; --fields replaces the row columns; ntime is the block-header time in Unix seconds"}
	prefix := strings.TrimSpace("axeos-axi " + command)
	fields := output.Object{{Name: "command", Value: label}, {Name: "description", Value: descriptions[label]}}
	if command == "" {
		fields = append(fields, output.Field{Name: "commands", Value: commands() + "; axeos-axi <command> --help; discover finds miners without --host; restart, tuning, fan, pool, pause and resume change the miner and send no write request without --confirm; host save stores a default host in one file, and no other command writes that file; skill install writes the agent skill file and needs no host; setup install writes the opt-in session hook of an agent"})
	}
	flags := output.Object{
		{Name: "flags", Value: output.Object{
			{Name: "host", Value: hostHelp},
			{Name: "fields", Value: fieldsHelp(command)},
			{Name: "json", Value: jsonFlagHelp},
			{Name: "help", Value: "--help; no network request"},
			{Name: "version", Value: versionFlagHelp},
		}},
		{Name: "timeout_s", Value: 4},
		{Name: "view_fields", Value: viewNames(command)},
	}
	if several {
		defaults := "; default columns: host," + strings.Join(severalViewColumns(command), ",") + ",error"
		if command == "stats" {
			defaults += "; state is added when a miner reports one"
		}
		flags = append(flags[:1:1], append(output.Object{{Name: "several_miners", Value: severalHelp + defaults}}, flags[1:]...)...)
	}
	if command == "stats" {
		flagList := flags[0].Value.(output.Object)
		flagList = append(flagList[:2:2], append(output.Object{
			{Name: "samples", Value: "--samples <n|all>; the newest n samples, or all samples; without --columns prints " + strings.Join(defaultHistoryColumns, ",") + "; cannot combine with --fields"},
			{Name: "columns", Value: "--columns <name,...>; sends the columns query to the miner and prints these columns and the timestamp; without --samples prints the newest sample; names: " + strings.Join(axeos.StatisticsColumns, ",") + "; firmware older than v2.11.0 ignores the query and answers its own older column names, so most named columns print null there; a column the miner omits prints null; cannot combine with --fields"},
		}, flagList[2:]...)...)
		flags[0].Value = flagList
	}
	if command == "asic" {
		flagList := flags[0].Value.(output.Object)
		flags[0].Value = append(flagList[:2:2], append(output.Object{{Name: "chips", Value: chipsHelp}}, flagList[2:]...)...)
	}
	if command == "firmware" {
		flagList := flags[0].Value.(output.Object)
		flagList = append(flagList[:2:2], append(output.Object{{Name: "check_release", Value: checkReleaseHelp}}, flagList[2:]...)...)
		flags[0].Value = flagList
		flags = append(flags, output.Field{Name: "release_timeout_s", Value: int(release.Timeout.Seconds())})
	}
	if readsInfoFields(command) {
		flags = append(flags, output.Field{Name: "conditional_fields", Value: strings.Join(conditionalInfoFields, ",")})
	}
	examples := []any{prefix + " --host 192.0.2.10", prefix + " --host 192.0.2.10 --fields " + exampleFields(command), prefix + " --help"}
	if command == "stats" {
		examples[2] = prefix + " --host 192.0.2.10 --samples 10 --columns fanRpm,wifiRssi"
	}
	if several {
		examples = append(examples, prefix+" --host 192.0.2.10 --host 192.0.2.11")
	}
	if command == "asic" {
		examples = append(examples, prefix+" --host 192.0.2.10 --chips")
	}
	if command == "firmware" {
		examples = append(examples, prefix+" --host 192.0.2.10 --check-release")
	}
	return append(fields, append(flags, output.Object{
		{Name: "private_fields", Value: "info/home/asic: stratumUser,fallbackStratumUser,pools,ssid,macAddr are explicit opt-ins"},
		{Name: "examples", Value: examples},
	}...)...)
}
