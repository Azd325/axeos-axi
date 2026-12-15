# axeos-axi

[![CI](https://img.shields.io/github/actions/workflow/status/Azd325/axeos-axi/ci.yml?branch=main)](https://github.com/Azd325/axeos-axi/actions/workflows/ci.yml) [![Latest release](https://img.shields.io/github/v/release/Azd325/axeos-axi)](https://github.com/Azd325/axeos-axi/releases) [![License](https://img.shields.io/badge/license-MIT-green)](LICENSE) [![Go version](https://img.shields.io/github/go-mod/go-version/Azd325/axeos-axi)](go.mod) [![Go Reference](https://pkg.go.dev/badge/github.com/Azd325/axeos-axi.svg)](https://pkg.go.dev/github.com/Azd325/axeos-axi)

An agent-ergonomic Go CLI for AxeOS Bitcoin miners, including Bitaxe.
It reads a miner and has six commands that change it: `restart`, `tuning`, `fan`, `pool`, `pause` and `resume`.
One more command, `host`, saves a default host in one file on this computer.
This is an independent tool, not affiliated with the Bitaxe project.
The [vision](VISION.md) records the agreed interface and the rules for accepting a change.

## Installation

Install the latest release with Go:

```sh
go install github.com/Azd325/axeos-axi/cmd/axeos-axi@latest
```

This installs `axeos-axi` in `GOBIN`, or in `GOPATH/bin` when `GOBIN` is not
set. The command becomes available after that directory is on `PATH`.

With Nix, run it with `nix run github:Azd325/axeos-axi -- --help`, or take `github:Azd325/axeos-axi` as a flake input and use `packages.${system}.axeos-axi`. A Nix build reports the version `dev-<short revision>`, not a release tag.

From a checked-out repository, use the launcher instead:

```sh
./bin/axeos-axi --help
```

The launcher builds the current checkout in the Nix development environment
and runs it. It requires Nix with flakes enabled and is intended for development,
not as a versioned installation.

## Use

The examples use the launcher of a checked-out repository; an installed `axeos-axi` takes the same arguments.

```sh
export AXEOS_HOST=192.0.2.10
bin/axeos-axi
bin/axeos-axi info
bin/axeos-axi asic
bin/axeos-axi asic --chips
bin/axeos-axi stats
bin/axeos-axi firmware
bin/axeos-axi firmware --check-release
bin/axeos-axi scoreboard
bin/axeos-axi wifi-scan --experimental
bin/axeos-axi logs
bin/axeos-axi watch --for 30
bin/axeos-axi health
bin/axeos-axi discover
bin/axeos-axi restart
bin/axeos-axi tuning --frequency 525 --core-voltage 1150
bin/axeos-axi fan --auto
bin/axeos-axi pool --url pool.example.org --port 3333
bin/axeos-axi pause
bin/axeos-axi resume
bin/axeos-axi host save 192.0.2.10
```

A command takes its miner from `--host <address>`, then from `AXEOS_HOST`, then from the saved host (see [Saved host](#saved-host)).
The saved host is the only file the tool keeps, and only `host save` writes it.
A command takes one miner, except the home view, `info`, `asic` (without `--chips`), `stats` (without `--samples` and `--columns`) and `firmware`, which accept `--host` more than once to read several miners in one call (see [Several miners](#several-miners)), and `restart`, `tuning`, `fan`, `pool`, `pause` and `resume`, which accept it to change several miners in one call (see [Writes to several miners](#writes-to-several-miners)).
`--host` given more than once on another command, or the same host twice, is a usage error with exit code 2, and no request is sent. `AXEOS_HOST` and the saved host each name one miner.
Every other flag that takes a value, such as `--fields`, `--lines` and `--timeout`, given more than once is a usage error with exit code 2.
Bare addresses use HTTP; explicit HTTP/HTTPS URLs with optional ports are accepted.
A browser address such as `http://192.0.2.10/#/` is accepted; the fragment is dropped.
Each request times out after four seconds; the `logs` request after fifteen, the `wifi-scan` request after twelve. Redirects are refused.
Each request to a miner goes directly to the miner; the proxy environment variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`) are ignored for it.
The GitHub request of `firmware --check-release` times out after ten seconds and uses the proxy environment variables.
The read commands send only GET requests to `/api/system/info`, `/api/system/asic`,
`/api/system/statistics`, `/api/system/firmware/checksum`, `/api/system/scoreboard`,
`/api/system/wifi/scan` and `/api/system/logs`, and mDNS queries from `discover`. `logs --follow` reads the WebSocket path
`/api/ws`, and `watch` reads the WebSocket path `/api/ws/live`. `logs --lines` and `logs --follow` also read `/api/system/info`
first, to find the private values to replace. Six commands change the miner, each only
with `--confirm`: `restart`, `pause` and `resume` each send one POST request to
`/api/system/restart`, `/api/system/pause` or `/api/system/resume`, and `tuning`,
`fan` and `pool` each send one PATCH request to `/api/system`. With several miners, each of the six
sends that request one time for each miner.

| Command | Default view |
| --- | --- |
| no arguments | ASIC model, firmware, current/1h/expected hashrate, temperatures, power, efficiency, fan, active pool URL, pool connection/fallback, shares, best difficulty, uptime, overheat and paused flags; the hostname only with `--fields hostname` |
| `info` | System versions (the hostname only with `--fields hostname`), board, heap, Wi-Fi state/signal, uptime, reset reason and active partition |
| `asic` | ASIC model/count/domains and frequency, core voltage, fan mode and temperature target |
| `asic --chips` | One row per ASIC chip: `chip` (index from 0), `hashrate`, `error_count` and `domains` (hashrate of each hash domain); no verdict |
| `stats` | Recorded sample count, logging interval and latest sample's hashrate, temperatures and power; with `--samples` or `--columns`, the newest samples as a table of named columns |
| `firmware` | Running partition, firmware version, image size and SHA-256 of the running image; no AxeOS release up to v2.15.4 has the checksum path, and those releases answer `not_supported` |
| `scoreboard` | One row per best-difficulty share, highest first: rank, difficulty and block-header time |
| `wifi-scan` | Experimental; runs only with `--experimental`. The number of networks the miner sees and, for each, signal strength (`rssi`) and `authmode`; network names only with `--fields ssid`. The scan can restart the miner on firmware without the upstream fix |
| `logs` | Line count and size in bytes of the miner log buffer; log lines only with `--lines`; with `--follow <seconds>`, each new line while it runs; private values replaced unless `--show-private` |
| `watch` | A live view of one miner for `--for <seconds>`: one row every `--interval` seconds (default 5) with hashrate, temperatures, power, fan, shares, overheat and paused flags |
| `health` | The verdict (`healthy`, `degraded`, `unhealthy` or `unknown`) and one row for each rule: result, value read, limit and reason. Exit code 4 for a degraded miner and 3 for an unhealthy miner |
| `discover` | One row per miner found on the local network: address for `--host`, mDNS hostname, family and firmware |
| `restart` | Without `--confirm`: the host, the request, the effect and the command that performs the restart; no request is sent. With `--confirm`: the result of the one restart request. With `--host` more than once: one row per miner |
| `tuning` | Without `--confirm`: the host, the request and its body, the present and the new value of each named setting, the effect and the command that performs the change; no write request is sent. With `--confirm`: the result of the one write request. With `--host` more than once: one row per miner |
| `fan` | Without `--confirm`: the host, the request and its body, the present and the new value of each named setting, the effect, the command that performs the change and the command that sets the previous values again; no write request is sent. With `--confirm`: the result of the one write request. With `--host` more than once: one row per miner |
| `pool` | Without `--confirm`: the host, the request and its body, the present and the new value of each named setting, the effect and the command that performs the change; no write request is sent. With `--confirm`: the result of the one write request. A pool user prints only with `--show-user`. With `--host` more than once: one row per miner |
| `pause`, `resume` | Without `--confirm`: the host, the request, the present and the new value of the paused state, the effect, the command that performs the change and the command that sets the previous state again; no write request is sent. With `--confirm`: the result of the one write request. With `--host` more than once: one row per miner |
| `host` | `host save <address>`: the saved host and the path of its file. `host show`: the saved host and the path. `host forget`: whether the command removed the file. `host` alone is a usage error with exit code 2 |
| `skill` | `skill install` only: the path of the skill file and whether the command wrote it |
| `setup` | One row per agent: the agent, the state (`installed`, `missing`, `stale` or `removed`) and the path of the hook file; for `codex`, also `codex_hooks_feature` (see Session hook) |
| `session` | `session dashboard` only: hashrate, temperature, power and firmware version of the miner, then command hints; `miner: not reachable` and the hints when the miner does not answer; the hints only without a host. Always exit code 0 |

By default, results, errors and help use [TOON](https://toonformat.dev/reference/spec.html)
on stdout. Exit codes: **0** success, **1** request/protocol/output error, **2** usage error, **3** an unhealthy miner (`health` only), **4** a degraded miner (`health` only).
`--json` on any command prints the same result as one JSON document: the same field names, values,
counts, empty states and help lines, in the same order. A TOON table becomes an array of objects, a
TOON list becomes an array. An error is one object with `error` (`code` and `message`) and `help`, with
the same exit code; a usage error honors `--json` when the flag is in the arguments. `--json` never prints
a value that the TOON output of the same call hides. Without `--json` the output is unchanged.
`--help` works on every command without contacting a miner. `-v`, `-V` and `--version`
print the bare version; with `--json` they print `{"version":"..."}`. Unknown flags and arguments are rejected.

## Saved host

`host` saves, shows and removes one default host, so a command needs neither `--host` nor `AXEOS_HOST`.

```sh
bin/axeos-axi host save 192.0.2.10
bin/axeos-axi host show
bin/axeos-axi
bin/axeos-axi host forget
```

The order is `--host`, then `AXEOS_HOST`, then the saved host.
A result that used the saved host prints one more line, `saved_host` with the address, before its other fields; the home view prints it after `bin` and `description`.
An error of such a call prints the line too. `logs --follow` and `watch` print it once, in their first result.
A result that used `--host` or `AXEOS_HOST` is unchanged, and the file is not read for it.
With none of the three, the error is `host_required` with exit code 2, and its help names `discover` and `host save`.

`host save <address>` validates the address as `--host` does and sends exactly one GET request to `/api/system/info` at that address.
It writes the file only when the answer is an AxeOS `info` answer: a JSON object with a `version` text and an `ASICModel` text.
It prints `saved_host` and `path`.
The stored address is the scheme and the host, with a port that is not the default: `host save 192.0.2.10` stores `http://192.0.2.10`.
The same address again is no error; the command makes the check again and writes the file again.
A failed check writes nothing and keeps a host saved before: an address that does not answer, or answers without JSON or with another HTTP status, is `miner_read_failed`, and a JSON answer that is no `info` answer is `not_a_miner`, both with exit code 1.
An invalid address is `invalid_host` with exit code 2, and no request is sent.

A `miner_read_failed` hint for the `info` read names `axeos-axi discover`; an HTTP status answer to that read has its own text, also for `host save`. A `discovery_failed` hint repeats the `--timeout` and `--fields` of the call, and an `invalid_host` hint repeats the command and the flags of the call, with the placeholder `192.0.2.10` for the refused `--host` and `<user>` for a pool user without `--show-user`.

`host show` prints `saved_host` and `path`; with no file it prints `saved_host: null` and a `state` line.
`host forget` removes the file and prints `removed: true`; with no file it prints `removed: false` and a `state` line, with exit code 0.
`host show` and `host forget` send no request. `host` alone is a usage error with exit code 2. `host` takes no `--host` and no `--fields`.

The file is `host` in the directory `axeos-axi` of the user configuration directory: `~/.config/axeos-axi/host` on Linux (or under `XDG_CONFIG_HOME`), `~/Library/Application Support/axeos-axi/host` on macOS and `%AppData%\axeos-axi\host` on Windows.
The commands print the path, with `~` for the home directory.
`host save` creates the file for the user only, writes a temporary file and renames it, and stores the address and nothing else.
No other command and no flag writes or removes the file. It stores one host; a list of hosts is not part of this command set.

A file that cannot be read, or that does not hold one address in the form `host save` writes, is the error `saved_host_invalid` with exit code 1.
The error names the path and `host forget`; the tool reads no host from such a file. `--host` and `AXEOS_HOST` still work, and `host save` replaces the file.

`restart`, `tuning`, `fan`, `pool`, `pause` and `resume` work with the saved host as they do with `--host`: the preview and the result of a confirmed write print `saved_host` and `host` with the address of the miner, and the `execute` command of the preview names it with `--host`.

## Agent integrations

`skill install` writes the agent skill that is built into the binary. It needs no host, sends no request and reads no miner.

```sh
axeos-axi skill install
axeos-axi skill install --path ~/.claude/skills
```

The default target is `~/.agents/skills/axeos-axi/SKILL.md`. `--path <directory>` selects another parent directory.
The command prints the absolute path, shown with `~` when it is under the home directory, and whether it wrote the file. The command does not expand a `~` inside `--path`. A repeated install with the same content writes nothing.
A test fails when the help block inside the skill differs from `axeos-axi --help`.

### Session hook

`setup` installs an opt-in hook that prints a short view of the miner at the start of each agent session. The hook and the skill are two ways to give an agent the same knowledge; one of them is enough.

```sh
axeos-axi setup install --agent all
axeos-axi setup check --agent claude
axeos-axi setup uninstall --agent opencode
```

`--agent` takes `claude`, `codex`, `opencode` or `all`, and is required. No other command writes a hook.

| Agent | Hook |
| --- | --- |
| `claude` | `SessionStart` entry in `~/.claude/settings.json` |
| `codex` | `SessionStart` entry in `~/.codex/hooks.json`, and `[features].hooks = true` in `~/.codex/config.toml` |
| `opencode` | plugin `~/.config/opencode/plugins/axeos-axi.ts` |

The tool writes no file besides the hook, with one exception: `setup install --agent codex` also ensures `[features].hooks = true` in `~/.codex/config.toml`, because Codex does not run hooks without it. It changes only that setting and keeps every other line, comment and the order of the file byte for byte; it creates the file with only that setting when the file does not exist. The result line `codex_hooks_feature` reports `added`, `enabled` (already true), or `changed_from_false` when the file held `hooks = false` and the install set it to true. `check` reports it as `enabled`, `disabled`, `missing` or `unverifiable`. `uninstall` leaves the setting, because other tools can depend on it. A configuration file that the tool cannot edit safely, such as an inline `features` table, a `features.hooks` table, a duplicate key, a value that is not a boolean or a leading byte order mark, is an error: nothing is written, including the hook, and the message asks for the setting to be set by hand. A hook is the tool's own when its command carries the text `axeos-axi-session-hook`, whatever its other fields. `install` replaces every own hook with one current hook and never adds a second one, also after a hand edit. `uninstall` removes every own hook, drops an entry whose hooks become empty, then removes the `SessionStart` key and the `hooks` key when they are empty; hooks without that text stay unchanged, also in the same entry, and a settings file stays in place. The hook command names the program `axeos-axi` when `PATH` resolves that name to the running executable, and stores the absolute path of the executable otherwise. A repeated install that would write the same content writes no file and reports the state `unchanged`; an install from another path or in the other form replaces the command and keeps one hook. `check` reports `stale` when the program that the hook names no longer exists, and `install` replaces a stale hook. A `check` that reports `missing` or `stale` prints a help line `axeos-axi setup install --agent <agent>` for each such agent. A file that is not valid JSON, or a plugin path with other content, is an error and nothing is written.

The hook runs `axeos-axi session dashboard`:

- It prints hashrate, temperature, power and firmware version, then command hints. It prints no pool user, payout address, hostname, IP or MAC address and no Wi-Fi name.
- With a host saved by `host save` it sends one `GET /api/system/info` with a timeout of 1 second. Without a host it sends no request, runs no discovery and prints the hints only.
- When the miner does not answer in time, answers with an error or answers with a malformed body, it prints the line `miner: not reachable` and the hints. The line names no host.
- It always exits with code 0, so the hook never fails or delays the session start by more than the timeout.

## Discovery

`discover` browses mDNS for the service type `_axeos._sub._http._tcp.local`, the `_axeos`
subtype that AxeOS registers on its HTTP service. It takes neither `--host` nor `AXEOS_HOST`,
sends only mDNS queries and calls no miner API. It stores nothing: no cache and no default host.
The command always waits the full `--timeout <seconds>` (default 3, whole seconds from 1 to 60).
Zero miners is a definitive result with exit code 0.

```sh
bin/axeos-axi discover
bin/axeos-axi discover --timeout 10 --fields address,hostname,board,asic,asic_count
```

`address` is the IPv4 address, or the `.local` hostname when the miner advertised no address;
a port other than 80 is appended. `family`, `firmware`, `board`, `asic` and `asic_count` come
from the TXT records of the advertisement and are `null` when a miner does not send them.
`port` is the advertised HTTP port. `instance` is the service instance name; it carries a MAC
suffix and is absent from default output. mDNS stays inside one network segment, and firmware
that does not register the `_axeos` subtype is not found.

## Health

`health` judges one miner. It sends exactly one request, `GET /api/system/info`, and prints the
verdict and one row for each rule: `rule`, `result`, `value` (what it read), `limit` (what it
used) and `reason`. The result of a rule is `ok`, `degraded`, `failed`, `too_early` or `unknown`. `degraded`,
`failed`, `unknown` and `too_early` also list the rule names. No other command prints a verdict. The limits
are fixed; no flag changes them, and `--fields` is refused.

```sh
bin/axeos-axi health --host 192.0.2.10
```

| Rule | Failed | Degraded |
| --- | --- | --- |
| `power_fault` | the miner reports a power fault | |
| `hardware_fault` | the miner reports a hardware fault | |
| `overheat_mode` | overheat mode is active | |
| `mining_paused` | mining is paused | |
| `fallback_pool` | the miner runs on the fallback pool | |
| `hashrate` | `hashRate_1h` is below 80 % of `expectedHashrate` | below 90 % of `expectedHashrate` |
| `chip_temperature` | | `temp` is at least 70 C; ok again below 67 C |
| `regulator_temperature` | | `vrTemp` is at least 90 C; ok again below 87 C |
| `rejected_shares` | more than 5 % of all shares are rejected | more than 2 % of all shares are rejected |
| `fan` | `fanrpm` is 0 while `hashRate` is above 0 | |
| `reduced_after_overheat` | | the fan is manual at 100 % |

A failed rule wins over a degraded rule. `hashrate` and
`rejected_shares` give `too_early` in the first 10 minutes of uptime; the reason says "too early to
judge". `rejected_shares` is also `too_early` with 0 shares. A second fan is not judged. The firmware
resets the share counters when it switches to the fallback pool.

`chip_temperature` and `regulator_temperature` print both limits. On one read the command applies the
enter limit (70 C and 90 C). A caller that remembers the previous result uses the clear limit (67 C
and 87 C). Overheat mode stays the critical temperature check.

`reduced_after_overheat` is degraded when the fan is manual at 100 %. It is ok when the fan is
automatic, including at 100 %, and when a manual fan is below 100 %. Frequency back at a remembered
value also clears it. This command stores no frequency, so it does not judge that case. The limit
text states it for a caller that remembers the frequency.

The firmware sends `power_fault` and `hardware_fault` only while a fault exists. A missing fault
field is `ok` when the miner sends `uptimeSeconds`, which shows that the miner reports faults.
For every other rule a missing field makes the rule `unknown`, never `ok`.

Exit codes: **0** `healthy`, **4** `degraded` (no failed rule, at least one degraded rule), **3**
`unhealthy` (at least one rule failed), **1** `unknown` or a failed read (`miner_read_failed`), **2**
usage error. A degraded rule wins over an unknown rule. A miner with an `unknown` rule and no failed
or degraded rule gets the verdict `unknown` and exit code 1, because a missing value is never an
inferred healthy state. A `too_early` rule does not change the verdict. A failed read prints no verdict.

## Restart

`restart` changes the miner: the miner restarts and stops hashing until it is up again.
It takes one miner, through `--host`, `AXEOS_HOST` or the saved host, and no `--fields`.
With `--host` more than once it restarts several miners (see [Writes to several miners](#writes-to-several-miners)).

```sh
bin/axeos-axi restart --host 192.0.2.10
bin/axeos-axi restart --host 192.0.2.10 --confirm
```

Without `--confirm` the command sends no request. It prints `sent: false`, the host, the
request, the effect and, as `execute`, the command line that performs the restart.
With `--confirm` it sends exactly one request, `POST /api/system/restart`, without a query or
a body and with no read before or after it. The miner answers before it restarts.
HTTP 200 is success: the command prints `sent: true` and exits with code 0. Firmware v2.13.0
and newer answers JSON and older firmware answers plain text; the command does not read the body.
Each other outcome is an error with exit code 1 that states whether the request was sent:
`restart_not_sent` when no connection to the miner was made, `restart_unconfirmed` when the
miner closed the connection or did not answer in four seconds, and `restart_failed` when the
miner answered a status other than 200, such as 401 for a client outside the allowed
network range. The command does not repeat the request and does not wait for the miner to
come up again; `info` shows `uptime_s` and `reset_reason` after the restart.

## Pause and resume

`pause` changes the miner: the ASIC stops hashing and power drops. `resume` starts mining again.
The firmware keeps the paused state in memory only, so a restart also resumes mining.
`info` reports the state as `miningPaused`, and `health` fails its `mining_paused` rule while it is paused.
Each command takes one miner, through `--host`, `AXEOS_HOST` or the saved host, and no `--fields`.
With `--host` more than once it changes several miners (see [Writes to several miners](#writes-to-several-miners)).

```sh
bin/axeos-axi pause --host 192.0.2.10
bin/axeos-axi pause --host 192.0.2.10 --confirm
bin/axeos-axi resume --host 192.0.2.10 --confirm
```

Without `--confirm` the command sends one `GET /api/system/info` and no write request. It prints
`sent: false`, the host, the request, `mining_paused_present`, `mining_paused_new`, the effect, as
`execute` the command line that performs the change, and as `restore` the command line that
sets the previous state again.
With `--confirm` it sends exactly one request, `POST /api/system/pause` or
`POST /api/system/resume`, without a query or a body and with no read before or after it.
HTTP 200 is success: the command prints `sent: true` and exits with code 0.
Each other outcome is an error with exit code 1 that states whether the request was sent:
`pause_not_sent`, `pause_unconfirmed` and `pause_failed`, and the same three codes with
`resume_`. The command does not repeat the request.

Firmware v2.14.0 and newer has both paths. On older firmware the command answers
`not_supported`: the preview finds no `miningPaused` in `info`, and a confirmed request gets
HTTP 404, 405 or the redirect to the captive portal, which changes nothing.

## Fan

`fan` changes the miner: it sets the automatic fan mode, the temperature target, the minimum fan speed
or a combination. It takes the miner from `--host`, `AXEOS_HOST` or the saved host. With `--host` more
than once it changes several miners (see [Writes to several miners](#writes-to-several-miners)).

```sh
bin/axeos-axi fan --host 192.0.2.10 --auto
bin/axeos-axi fan --host 192.0.2.10 --auto --confirm
bin/axeos-axi fan --host 192.0.2.10 --target 60 --min-speed 30
```

| Flag | Setting | Accepted values |
| --- | --- | --- |
| `--auto` | automatic fan mode | none |
| `--target <C>` | temperature target of automatic mode | 35 to 66 |
| `--min-speed <percent>` | lowest speed of automatic mode | 0 to 99 |

The miner reports no list of these values, so the ranges are those of the firmware settings table. A
value outside its range is a usage error, and no request is sent.

After an overheat (ASIC above 75 °C or voltage regulator above 105 °C), the firmware leaves the fan in
manual mode at 100 %. `--auto` sets automatic mode again. While the miner is overheated, paused or
without a pool, the firmware holds its own fan speed.

Without `--confirm`, the command sends one `GET /api/system/info` and no write request. It prints
`sent: false`, the host, the request and its `body`, one row in `settings` for each named setting with
`present`, `new` and `changes`, the effect, as `execute` the command line that performs the change, and
as `restore` the command line that sets the previous values again.

No flag selects manual mode, so `--auto` on a miner in manual mode cannot be reversed by this tool.
`notes` then says so and gives the manual speed before the write; the browser UI can set it again.
`restore` holds only the other named settings, or `null` when none is named. Without `--auto`, a
miner in manual mode gets a note that the target and the minimum speed apply only in automatic mode.

With `--confirm` it reads the present values again and sends exactly one `PATCH /api/system` that
carries only the named keys (`autofanspeed`, `temptarget`, `minFanSpeed`). A miner that reports no
present value for a named setting is refused with `present_value_unknown`. A present value outside the
range of its flag is refused with `not_reversible`. A failed write is `fan_not_sent`,
`fan_unconfirmed` or `fan_failed`.

## Tuning

`tuning` changes the miner: it sets the ASIC frequency in MHz, the core voltage in mV, or both.
The values are active at once, without a restart, and the miner keeps them across a restart.
The command does not restart the miner. It takes the miner from `--host`, `AXEOS_HOST` or the saved host,
and no `--fields`. With `--host` more than once it changes several miners (see [Writes to several miners](#writes-to-several-miners)).

```sh
bin/axeos-axi tuning --host 192.0.2.10 --frequency 525
bin/axeos-axi tuning --host 192.0.2.10 --frequency 525 --core-voltage 1150 --confirm
bin/axeos-axi tuning --host 192.0.2.10 --frequency default
```

`--frequency <MHz>` and `--core-voltage <mV>` take whole numbers. A call with neither flag, or
with one of them given more than once, is a usage error with exit code 2 and sends no request.
Each flag also takes the word `default`. It is the default that the miner reports for that setting,
`defaultFrequency` or `defaultVoltage` of `/api/system/asic`. The preview and the result print its number,
and the `execute` command keeps the word. `no_default_value` is the error when the miner reports no default.
Each call first sends two GET requests: `/api/system/info` for the present values and
`/api/system/asic` for the lists of allowed values, `frequencyOptions` and `voltageOptions`.
Without `--confirm` the command sends no write request. It prints `sent: false`, the request,
its `body`, one `settings` row for each named setting with its present value and its new value,
the effect and, as `execute`, the command line that performs the change.
With `--confirm` it sends exactly one request, `PATCH /api/system`. The body carries each
named setting: `frequency`, `coreVoltage` or both. HTTP 200 is success: the
command prints `sent: true` and, in `help`, the command line that sets the previous values again.

Firmware v2.15.3 checks only that each value is a number from 1 to 65535, so the command holds
a value to the list that the miner reports. It has no built-in list. Each refusal is an error with exit
code 1, in the preview and in the confirmed call, and sends no write request:
`value_not_allowed` when a value is not in the list, with the allowed values in the message;
`no_allowed_values` when the miner reports no list for a named setting;
`present_value_unknown` when the miner reports no present value for a named setting; and
`not_reversible` when the present value is not in the list, because the command could not set
that value again. The present value is outside the list after overclock mode stored such a value
or after the firmware reduced the values in an overheat event.
A new value that equals the present value is not an error: its row has `changes: false`, and
the confirmed call sends the one write request with that value. This is also true for each of several miners.
A failed read is `miner_read_failed`, or `not_supported` for firmware without the `asic` path.
Each failed write states whether the request was sent: `tuning_not_sent`, `tuning_unconfirmed`
when the miner closed the connection or did not answer in four seconds, and `tuning_failed`
when the miner answered a status other than 200, such as 400 for a rejected value or 401 for a
client outside the allowed network range. The command does not repeat the request;
`asic` shows `frequency_mhz` and `core_voltage_set_mv` after the change.

## Pool

`pool` changes the miner: it sets the URL, the port or the user of the primary pool and of the
fallback pool. The miner stores the values at once and keeps them across a restart. An open pool
connection uses the old values until the miner restarts or connects again. The command does not
restart the miner; `restart` does. It takes one miner, through `--host`, `AXEOS_HOST` or the saved host, and no
`--fields`. With `--host` more than once it changes several miners (see [Writes to several miners](#writes-to-several-miners)).

```sh
bin/axeos-axi pool --host 192.0.2.10 --url pool.example.org --port 3333
bin/axeos-axi pool --host 192.0.2.10 --fallback-user example-worker --show-user --confirm
```

| Flag | Pool | Value |
| --- | --- | --- |
| `--url <host>` | primary | Host name or address, 1 to 255 bytes, without a scheme, a port or a space |
| `--port <port>` | primary | Whole number from 1 to 65535 |
| `--user <user>` | primary | 1 to 255 bytes |
| `--fallback-url <host>` | fallback | Same rule as `--url` |
| `--fallback-port <port>` | fallback | Same rule as `--port` |
| `--fallback-user <user>` | fallback | Same rule as `--user` |

A call with none of these flags, with one of them given more than once, or with a value outside
its rule is a usage error with exit code 2 and sends no request. Firmware v2.15.3 also stores a
URL with a scheme such as `stratum+tcp://` or with a port, and the miner cannot connect to it;
the command refuses both, also an address in brackets such as `[2001:db8::10]:3333`.

Firmware v2.15.3 keeps the pools as a list `pools` of at most 8 slots. `primaryPoolIndex` and
`secondaryPoolIndex` name the slot of the primary pool and of the fallback pool. The firmware
replaces the whole record of a slot in one write: a field that the request omits goes back to
its default. The command therefore reads the record and sends it back complete:

1. Each call sends one GET request, to `/api/system/info`.
2. For each pool with a named setting, the command copies the record that the miner reported
   and replaces the named settings.
3. With `--confirm` it sends exactly one request, `PATCH /api/system`, with the body
   `{"pools":[...]}`. The body carries the complete record of each pool with a named setting,
   also when a new value equals the present value.

The values between the read and the write are not locked. When a second client changes a field
of the same pool after the read, the write sets that field back to the value that was read.

Without `--confirm` the command sends no write request. It prints `sent: false`, the request,
its `body`, one `settings` row for each named setting with its present value and its new value,
the effect and, as `execute`, the command line that performs the change. HTTP 200 is success for
the confirmed call: the command prints `sent: true` and, in `help`, the command line that sets
the previous values again. Each pool flag in a printed command line has the form
`--flag=value`, which the command also accepts for a value that starts with `-`.

The pool user can identify the owner. By default a `settings` row for a user prints `set` as the
present and as the new value, with `changes`, and the `body` and `execute` print a placeholder.
`--show-user` prints each user. The miner does not report the previous user after a change. With
`--confirm`, a call that names `--user` or `--fallback-user` without `--show-user` is therefore a
usage error with exit code 2 and sends no request. The `execute` line of a preview that names a
user without `--show-user` has `--show-user`, and `help` says so. With `--show-user` the
confirmed result prints the previous user in the command line that sets it again.
The command cannot set a password and never prints one. The miner reports each password as
`*****`, and a record with that value keeps the stored password, so each write sends it. The
pool certificate is carried in the request and printed as `<not printed>`.

Each refusal is an error with exit code 1, in the preview and in the confirmed call, and sends
no write request:
`not_supported` when the miner reports no `pools` list with both indexes; the write of firmware
without that list is not traced;
`same_slot` when the primary and the fallback pool are the same slot;
`no_pool_in_slot` when the slot of a named pool has no pool, because the command cannot remove
a pool again;
`present_value_unknown` when the miner reports no URL, port or user for a named pool; and
`not_reversible` when the present value of a named setting is outside the rule of its flag,
because the command could not set that value again. A setting that the call does not name goes
back to the miner as read, also when it is outside the rule; the firmware answers 400 for an
empty text, and the command then reports `pool_failed`.
A failed read is `miner_read_failed`. Each failed write states whether the request was sent:
`pool_not_sent`, `pool_unconfirmed` when the miner closed the connection or did not answer in
four seconds, and `pool_failed` when the miner answered a status other than 200, such as 400
for a rejected record or 401 for a client outside the allowed network range. The firmware
checks each record before it stores one. When the request was sent, `help` also has the command
line that sets the previous values again; a user is in it only with `--show-user`. The command
does not repeat the request;
`info --fields stratumURL,stratumPort,fallbackStratumURL,fallbackStratumPort` shows the pool
values that the miner reports.

Firmware v2.15.3 reports the pool values from before a write on the next read, and the stored
values are the new ones. A successful `pool` result, and a several-miner result with a changed miner, say so in `note`.
A `pool_unconfirmed` result says so in `help`, because that write can be stored. `pool_failed` and
`pool_not_sent` do not say so, because no write was stored. A second `pool` call
directly after the first reads those old values, so its preview and its restore command can show
the value from before the first write. It also sends the old complete record, so it sets the first
change back. The restore command that the first call printed is the correct one.

## Several miners

The home view, `info`, `asic` (without `--chips`), `stats` (without `--samples` and `--columns`) and `firmware` read several miners in one call when `--host` is repeated:

```sh
bin/axeos-axi info --host 192.0.2.10 --host 192.0.2.11
bin/axeos-axi firmware --host 192.0.2.10 --host 192.0.2.11 --fields version
```

The result starts with `count` and `failed`, then `miners`: a table with one row per miner in the order of the flags.
Default tables have four columns, with `host` first and `error` last:

| Command | Data columns |
| --- | --- |
| Home view | `hashrate`, `temperature` |
| `info` | `firmware`, `uptime_s` |
| `asic` | `frequency_actual_mhz`, `core_voltage_actual_mv` |
| `stats` | `sample_count`, `hashrate_ghs` |
| `firmware` | `version`, `sha256` |

`--fields` replaces the data columns and accepts every field of the single-miner view or exact API field names. Default JSON uses the same four columns.
`host` prints the address as typed. A value the miner does not send is `null`.
A miner that fails keeps its row: `error` carries the error code (`miner_read_failed`, `not_supported`, `invalid_statistics`) and the value columns are `null`. The other miners still print.
The exit code is 0 when each miner answered, 1 when any miner failed and 2 for a usage error.
The miners are read at the same time, each with the four-second timeout, and each miner gets the same requests as a call with one `--host`.
A call with one `--host` prints exactly what it printed before.
A help line names the command that prints the error message of a failed miner, up to three lines.
Each default table with an answering miner adds one hint: the command with the `--host` flags of the call and `--fields <names>`, and a pointer to its `--help` for the names. A default `stats` table adds a `state` column when a miner reports a state, such as disabled statistics logging.

`AXEOS_HOST` and the saved host each name one miner. The same host twice, an invalid host, or several hosts on `asic --chips`, `scoreboard`, `stats --samples`, `stats --columns`, `wifi-scan`, `logs`, `watch` or `health` is a usage error with exit code 2, and no request is sent.

## Writes to several miners

`restart`, `tuning`, `fan`, `pool`, `pause` and `resume` change several miners in one call when `--host` is repeated:

```sh
bin/axeos-axi pool --host 192.0.2.10 --host 192.0.2.11 --fallback-port 3334
bin/axeos-axi pool --host 192.0.2.10 --host 192.0.2.11 --fallback-port 3334 --confirm
bin/axeos-axi restart --host 192.0.2.10 --host 192.0.2.11
bin/axeos-axi pause --host 192.0.2.10 --host 192.0.2.11
bin/axeos-axi tuning --host 192.0.2.10 --host 192.0.2.11 --frequency 525
bin/axeos-axi fan --host 192.0.2.10 --host 192.0.2.11 --auto
bin/axeos-axi tuning --host 192.0.2.10 --host 192.0.2.11 --frequency default --core-voltage default
```

The list of miners is explicit. No flag takes the hosts from `discover`, and `AXEOS_HOST` and the saved host each name one miner.
The same host twice is a usage error with exit code 2, and no request is sent. The comparison uses the scheme, the host and the port; two names of one miner are two hosts.
A call with one `--host` prints exactly what it printed before and sends the same requests.

Each call starts with the check: one GET request to `/api/system/info` for each miner, all at the same time. `tuning` also sends one GET request to `/api/system/asic` for each miner.
A miner fails the check when the read fails (`miner_read_failed`) or when `pool`, `tuning`, `fan`, `pause` or `resume` refuses the write for that miner as a call with one miner does (`pause` and `resume`: `not_supported`; `fan`: `present_value_unknown`, `not_reversible`; `pool`: `not_supported`, `same_slot`, `no_pool_in_slot`, `present_value_unknown`, `not_reversible`; `tuning`: `not_supported`, `no_allowed_values`, `no_default_value`, `value_not_allowed`, `present_value_unknown`, `not_reversible`).

`tuning` takes one value for all named miners, and the list of each miner must have it. No call gives a value for each miner.
When the list of one miner lacks the value, no miner is changed: the row of that miner has `value_not_allowed` in `error`, and the table gets the column `allowed` with the list of that miner for the refused setting, such as `frequency_mhz: 400, 490, 525`.
The word `default` is for each miner its own default, and the column of the new value prints that number.

Without `--confirm` the command sends no write request. It prints `sent: false`, `count`, `failed`, the table `miners`, the effect and, as `execute`, the complete command line.
`miners` has one row per miner in the order of the flags. `failed` counts the rows with an error.

| Command | Columns without `--confirm` | Columns with `--confirm` |
| --- | --- | --- |
| `restart` | `host`, `uptime_s`, `changes`, `error` | `host`, `uptime_s`, `result`, `error` |
| `pause`, `resume` | `host`, `mining_paused_present`, `mining_paused_new`, `changes`, `restore`, `error` | `host`, the same values, `result`, `restore`, `error` |
| `fan` | `host`, the present and the new value of each named setting (`temperature_target_c_present`, `temperature_target_c_new`, `fan_min_pct_present`, `fan_min_pct_new`; with `--auto` also `fan_mode_present`, `fan_mode_new` and `fan_manual_pct_present`), `changes`, `restore`, `error` | `host`, the same values, `result`, `restore`, `error` |
| `pool` | `host`, the present and the new value of each named setting (such as `fallback_port_present` and `fallback_port_new`), `changes`, `error` | `host`, the same values, `result`, `restore`, `error` |
| `tuning` | `host`, the present and the new value of each named setting (`frequency_mhz_present`, `frequency_mhz_new`, `core_voltage_set_mv_present`, `core_voltage_set_mv_new`), `changes`, `error` | `host`, the same values, `result`, `restore`, `error` |

A miner that fails the check keeps its row: `error` has the error code and the value columns are `null`.
The exit code of such a preview is 1. A help line names the command that prints the error message of that miner, up to three lines.
The `body` of a `pool`, `tuning` or `fan` request is not printed for several miners; a call with one `--host` prints it.

With `--confirm` the command writes only when each miner passes the check:

1. When a miner fails the check, no write request goes to any miner. Each row has the result `not_attempted`, and the row of the failed miner has the error code.
2. When each miner passes, the miners get the write request one after the other, in the order of the flags: one request for each miner.
3. The first failed write stops the call. That row has the result `failed` and the error code (`restart_not_sent`, `restart_unconfirmed` or `restart_failed`, and the same three codes with `pool_`, `tuning_`, `fan_`, `pause_` or `resume_`; a `pause` or `resume` on firmware without the path has `not_supported`). Each later row is `not_attempted`. The `result` line has the error message.

The command does not set a changed miner back by itself. For `pool`, `tuning`, `fan`, `pause` and `resume`, the column `restore` has the complete command line that sets the previous values of that one miner again.
It is printed for each `changed` miner and for a `failed` miner that got the request; the preview of `pause`, `resume` and `fan` also prints it for each miner that passes the check. A pool user is in it only with `--show-user`, and a confirmed change of a user needs `--show-user`, as with one miner.
A restart has no command that reverses it, and the result says so.

`sent` is `true` when one or more write requests were sent, and `changed` counts the miners with the result `changed`.
The exit code is 0 only when each result is `changed`. It is 1 for each other result and 2 for a usage error.

## Fields, units and privacy

Default views are deliberately small. `--fields` replaces the data fields with a
comma-separated selection, preserving the requested order. Select the view names
listed in command help or exact top-level JSON field names from the
[AxeOS API](https://github.com/bitaxeorg/ESP-Miner/blob/master/main/http_server/openapi.yaml).
`asic` also accepts fields from `info`; `asic --chips` accepts only its column names, as row columns; `stats` accepts its statistics-response fields;
`firmware` accepts its checksum-response fields;
`scoreboard` and `wifi-scan` accept only the view names in their help, as row columns;
`discover` accepts only the view names in its help;
`logs`, `health`, `restart`, `tuning`, `fan`, `pool`, `pause` and `resume` do not take `--fields`; `stats` does not combine `--fields` with `--samples` or `--columns`.
For `info`, `asic`, `watch` and the home view, firmware v2.15.3 sends some fields only on a condition,
for example `power_fault` during a fault. `--help` lists them as `conditional_fields`.
With `--fields`, such a name that the miner omits prints `null`.
The single-miner home view prints four hints: `health` for a verdict, `info` for detail, `discover` for other miners and `--help` for all commands. `health` and `info` carry the selected host, including a saved host. With `--fields` it prints no `help` field. The write commands and `skill install` are listed in `--help`.
Raw API field values retain their API units; normalized view names/values state units.
Missing view values are `null` or `unknown`, never an inferred healthy state.

```sh
bin/axeos-axi --host 192.0.2.10 --fields hashrate,temperature,power_w
bin/axeos-axi info --fields firmware,board,heap_free_bytes
bin/axeos-axi asic --fields frequencyOptions,voltageOptions
bin/axeos-axi stats --fields labels,statistics
bin/axeos-axi scoreboard --fields rank,difficulty,job_id,nonce
bin/axeos-axi info --fields stratumUser,fallbackStratumUser,ssid,macAddr
```

Pool users, Wi-Fi name, the network names of `wifi-scan`, MAC, the `pools` configuration list, coinbase outputs and scriptsig
are absent from default output. Explicit raw-field selection can expose private data,
including users inside `pools`; avoid publishing that output.
`logs --lines` replaces the pool users, the MAC and the Wi-Fi name that the miner reports by
`<pool-user>`, `<mac>` and `<wifi-name>`, and any string in the form of a MAC address by `<mac>`.
A reported value that is a common word is replaced everywhere, so the value can be guessed from the output.
The replacement also works from the form of the line, whatever the miner reports: every output of a
`Coinbase outputs` listing, the Bitcoin payout address included, becomes `<payout-address>` (a script such as
`OP_RETURN` becomes `<output-script>`), the `Scriptsig` text becomes `<scriptsig>`, and the `params` of a received
`mining.notify` message, the block template with the pool tag and the payout script, become one placeholder that
names it. The user in a sent `mining.authorize` or `mining.submit` message is replaced by `<pool-user>`.
The first line of the log buffer, when it has no log prefix and is not `--- SYSTEM RESTART ---`, is the cut end of a longer line and becomes `<redacted: cut end of a longer line>`.
`--follow` replaces every piece of a line longer than 64 KiB by the same placeholder.
`--lines` or `--follow` with `--show-private` prints log lines as the miner wrote them, and they can contain the
pool user, the payout address, the block template, hostnames and the Wi-Fi name. IP addresses, hostnames and pool
addresses are not replaced.
Efficiency is `power_w * 1000 / current_hashrate_ghs` in J/TH; zero/missing hashrate
makes efficiency unknown. Hashrate is GH/s, temperatures are Celsius, tuning voltage
is mV, frequency is MHz and uptime is seconds.
`pool_connection` preserves AxeOS's reported connection information (for example,
`IPv4`); it is not an independently verified pool-health check.
Statistics timestamps are milliseconds since miner boot, not wall-clock dates.
`stats` reports logging disabled definitively when `statsFrequency` is zero, and
reports zero recorded samples when enabled logging has no data. An empty-state explanation
remains present with `--fields`, `--samples` and `--columns`.
Sample history is not dumped by default. `stats --samples <n|all>` prints the newest n samples,
or all of them, as a table with the timestamp and the columns `hashrate`, `hashrate_1h`, `asicTemp`,
`vrTemp` and `power`, oldest first and newest last, with `sample_count` (all samples the miner holds)
and `shown_samples`. `stats --columns <name,...>` prints the named columns instead; without `--samples`
it prints the newest sample only. A name outside this list is a usage error, and no request is sent:
`hashrate`, `hashrate_1m`, `hashrate_10m`, `hashrate_1h`, `errorPercentage`, `asicTemp`, `asicTemp2`,
`vrTemp`, `asicVoltage`, `voltage`, `power`, `current`, `fanSpeed`, `fanRpm`, `fan2Rpm`, `wifiRssi`,
`freeHeap` and `responseTime`. The `timestamp` column is always printed. Only a call with `--columns`
sends the `columns` query (`GET /api/system/statistics?columns=...`); firmware older than v2.11.0 has
no such query and answers its own older column names (v2.10.1: `hashRate`, `temp`, `vrTemp`, `power`,
`voltage`, `current`, `coreVoltageActual`, `fanspeed`, `fanrpm`, `wifiRSSI`, `freeHeap`, `timestamp`),
so most named columns print `null` there. A column the miner does not send prints `null`. The `help` line for
`--samples all` appears only when the output is cut.

```sh
bin/axeos-axi stats --samples 10
bin/axeos-axi stats --columns fanRpm,wifiRssi
bin/axeos-axi stats --columns fanRpm,wifiRssi --samples all
```
`firmware` sends one request, to the checksum path only. Its `sha256` is lowercase hex and
matches `sha256sum` of the flashed `esp-miner.bin`. Firmware without that path answers
HTTP 404 (v2.9.0 and newer) or HTTP 302 to `/` (v2.8.0 and older); the command then
reports `not_supported` with exit code 1 and does not follow the redirect.

`asic --chips` sends one request, to `/api/system/info` only, and does not read `/api/system/asic`.
It prints one row for each entry of `hashrateMonitor.asics`: `chip` is the index from 0, `hashrate` is
the total of the chip in GH/s, `error_count` is the raw error register count of the chip and `domains`
lists the GH/s of each hash domain. A value the miner does not send is `null`. AxeOS sends
`hashrateMonitor` only while its hashrate monitor runs; without it, and for an empty list, the command
prints `count: 0` and a `state` that names the reason, with exit code 0. It takes one miner, and
`--fields` selects the row columns.

`scoreboard` sends one request, to the scoreboard path only. The miner keeps at most 20 shares,
sorted by difficulty, and keeps them across restarts. `rank` is the position in that list;
the API does not send it. `ntime` is the block-header time of the share in Unix seconds.
`job_id`, `extranonce2`, `nonce` and `version_bits` are the proof fields of the share; they
identify neither the owner nor the network and appear only through `--fields`.
Zero shares is a definitive result with exit code 0. Firmware without the path gives
`not_supported`, by the same rule as `firmware`.
`wifi-scan` is experimental. It sends one GET request, to `/api/system/wifi/scan`, and the miner scans for networks: the scan changes and saves no setting.
With more than 20 access points in range, firmware without the upstream fix ([ESP-Miner pull request 2029](https://github.com/bitaxeorg/ESP-Miner/pull/2029)) writes past a 20-entry array, which can crash and restart the miner and so drop its Wi-Fi and pool connections; v2.15.4 and older do not have the fix. This was not reproduced on hardware.
Because of that risk, the command refuses to run without `--experimental` and then sends no request; the refusal names the risk and the fix. The retry hints of the refusal and of `scan_failed` repeat the `--fields` of the call.
The miner can take about ten seconds to answer, so this request times out after twelve seconds. The miner lists at most 20 networks. `rssi` is in dBm and `authmode` is the `wifi_auth_mode_t` number from 0 to 12. `ssid` prints only with `--fields`. Zero networks is a definitive result with exit code 0, and a scan that fails (HTTP 500, also while another scan runs) prints `scan_failed` with exit code 1.
Firmware without the path gives `not_supported`, by the same rule as `firmware`. The command has no minimum firmware version check.
`logs` without `--lines`, and `logs --lines` with `--show-private`, send one request, to the logs path only.
`logs --lines` without `--show-private` first sends one request to the info path, then one to the logs path;
if the info read fails, no log line is printed and the exit code is 1.
`--show-private` is valid only together with `--lines` or `--follow`. The miner answers with plain text: its log
buffer, at most 512 KiB, oldest line first; the buffer survives a soft restart. Without
`--lines` the command prints no log line: it prints `total_lines`, the response size
`size_bytes` and the commands that print lines. `--lines <n>` prints the newest n lines and
`--lines all` prints every line, in the order of the buffer, so the newest line is last;
`total_lines` and `shown_lines` state how many lines exist and how many are printed.
There is no filter or search. Blank lines are not counted. Terminal control sequences, such as the colour codes of the
firmware, are removed; with `--show-private` the text is otherwise unchanged. Zero lines is a definitive result
with exit code 0. Firmware without the path gives `not_supported`, by the same rule as `firmware`.

`logs --follow <seconds>` is a separate mode that prints each new log line of the miner while it runs.
The number is a whole number of seconds from 1 to 300 and is the time limit: a value outside this range
is a usage error, and no connection is made. The command ends by itself when the time is over or the
miner closes the connection; Ctrl-C closes the connection cleanly and ends with exit code 0.
`--follow` cannot be combined with `--lines` or `--fields`. `--show-private` works as in `logs --lines`:
without it the pool user, the MAC, the Wi-Fi name, the payout address and the block template are replaced in each line.
The miner sends only the lines that are new after the connection opens, so a follow shows no old line;
`logs --lines` reads the old lines.

With `--json`, the stream is one JSON object per line: `{"follow_limit_s":N}`, then one object for each
log line, such as `{"line_1":"..."}`, then one closing object with `lines`, `seconds_followed`, `ended`
and the other closing fields. A broken connection ends with one object that holds the closing fields and the error.

Without `--json`, the output is a stream of TOON fields, one per output line, so it is valid for a reader that takes it
line by line and for a reader that takes it whole. The first line is `follow_limit_s`. Each log line is
a field `line_1`, `line_2` and so on, printed when it arrives. The last lines are the closing state:
`lines`, `seconds_followed` and `ended`, which is `time_limit`, `closed_by_miner` or `interrupted`.
Zero lines in the time is a definitive result with a `state` line and exit code 0.
A connection that breaks in the middle prints the lines received so far and then a `connection_lost`
error with a fixed message and exit code 1; there is no reconnect. Other errors are `not_supported` (firmware without the
path), `connections_full` (HTTP 429), `access_refused` (HTTP 401), `handshake_failed`,
`protocol_error` (the miner sent data that is not a valid log stream) and `miner_read_failed` (the info
request or the connection failed). All of them end with exit code 1.

A follow holds 1 of the 10 WebSocket places of the miner. The web interface of the miner shares these
places, so a follow can fail with `connections_full` while others are connected. The tool has its own small
WebSocket client in `internal/ws`: it reads text frames, answers a ping and closes cleanly, refuses a frame
larger than 16 KiB (64 KiB for `watch`) and a message larger than 64 KiB, treats a masked frame from the server as a protocol
fault, and has no function that sends a data frame. The firmware has the path since v2.2.0; the limit of
10 places and the HTTP 429 answer exist since v2.10.0.

```sh
bin/axeos-axi logs --follow 30
bin/axeos-axi logs --follow 300 --show-private
```

### `watch`

`watch --for <seconds>` shows the values of one miner while they change. The number is a whole number
of seconds from 1 to 300 and is the time limit; without it the command is a usage error.
It opens one WebSocket to `/api/ws/live` and sends no other request. The miner sends its full state first
and then, at most every 500 ms, the values that changed. `watch` prints the first row when the full state
arrives and then one row every `--interval <seconds>` (default 5) with the latest values, not one for each change.

A row holds `elapsed_s` and the `hashrate`, `temperature`, `power_w`, `fan`, `shares`, `overheat` and `paused`
fields of the home view. `--fields` replaces the fields after `elapsed_s`; it takes view fields and exact API
field names, as the home view does, and a private value such as the hostname or the Wi-Fi name prints only when
named there.

The output is a stream: `watch_limit_s` and `interval_s`, then `row_1`, `row_2` and so on, each printed when it
is due, then `rows`, `seconds_watched` and `ended`, which is `time_limit`, `closed_by_miner` or `interrupted`.
With `--json` it is one JSON object per line. Ctrl-C closes the connection and ends with exit code 0.
A connection that breaks, or a miner that sends nothing for 10 seconds, ends with `connection_lost` and exit code 1,
so old values do not print as current. Other errors are `not_supported` (firmware without the path),
`connections_full`, `access_refused`, `handshake_failed`, `protocol_error` and `miner_read_failed`, all with exit code 1.
A watch holds 1 of the 10 WebSocket places of the miner, which the web interface and `logs --follow` share.
The firmware has the path in v2.14.2 and later releases that were traced (v2.15.3, v2.15.4).

```sh
bin/axeos-axi watch --for 30
bin/axeos-axi watch --for 60 --interval 2 --fields hashrate,power_w
```

### `firmware --check-release`

`firmware --check-release` compares the firmware version of the miner with the newest released version.
This is the one request of the tool that leaves the local network; it runs only with this flag.
Without the flag no command contacts a host other than the miner you name.
The command sends one request to the miner and one to GitHub. It reads `info` from the miner (the field `version`, which the firmware sets
from its application description; `axeOSVersion` is the web interface version and is not used).
Then it sends one HTTPS GET to `https://api.github.com/repos/bitaxeorg/ESP-Miner/releases/latest`.
The address is fixed in the code. The request has no token and no cookie, carries no value from the miner,
and its User-Agent is `axeos-axi/<version>` only. No redirect is followed. The command never downloads firmware.

The newest release is the one GitHub marks as latest, so a pre-release is ignored.
The command compares numerically by major, minor and patch, and only when the miner version and the
release tag both have the exact form `vMAJOR.MINOR.PATCH`. `comparison` is then `up_to_date`,
`update_available` or `newer_than_release`. For any other form (`v2.15.2rc0`, `v2.15.2rc0-30-gabc1234`,
`-dirty`, `Unknown`) the command prints both versions, `comparison: unknown` and a `reason`.

```text
miner_version: v2.15.3
release:
  tag: v2.15.3
  name: v2.15.3
  date: "2026-09-20T15:57:20Z"
  url: "https://github.com/bitaxeorg/ESP-Miner/releases/tag/v2.15.3"
comparison: up_to_date
help: "Run `axeos-axi firmware --host '<host>'` for the running firmware checksum"
```

The command does not read the checksum path, so it works also on every AxeOS release up to v2.15.4, which lacks that path. The `help`
line names the plain `firmware` command, which prints the checksum. If the release read fails (no network,
timeout, a rate limit, HTTP 403 without a rate limit, HTTP 5xx, an answer without a tag), the command prints `miner_version` and a `release_read_failed` error
with exit code 1. A failed miner read is `miner_read_failed`. The flag is a flag of `firmware` only, takes one
`--host`, and cannot combine with `--fields`; `--json` prints the same fields as one JSON document.

## Development

The layout follows [router-axi](https://github.com/Azd325/router-axi): `cmd/` entry
point, `internal/app` commands, `internal/axeos` API client, `internal/mdns` browser
and `internal/output` TOON.
Tests use sanitized recorded AxeOS v2.15.3 responses served by `httptest`, and a local fake of the GitHub answer, and run
offline with `go test ./...`. The statistics fixture contains three recorded rows.
The firmware checksum, scoreboard and logs fixtures are written from the API schema, not recorded.
`discover` is tested against a fake browser and hand-built mDNS packets.
The tests set the home and configuration directory variables to a temporary directory, so no test reads or writes the saved host of the user.
The output layer keeps ordered view fields and sorts raw API object keys.
API JSON numbers use Go's float64 precision.

```sh
nix develop --no-pure-eval --command check
```

See [CONTRIBUTING.md](CONTRIBUTING.md). Release maintainers follow [RELEASING.md](RELEASING.md); security reports belong in [SECURITY.md](SECURITY.md). Licensed under [MIT](LICENSE).
