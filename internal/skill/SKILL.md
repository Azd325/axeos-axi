---
name: axeos-axi
description: Read an AxeOS or Bitaxe Bitcoin miner (health verdict, ASIC, statistics, firmware, shares, logs, discovery) and restart it, pause and resume mining, tune frequency and core voltage, set its fan, or set its pools with confirmation, through the axeos-axi CLI. Use when an agent works with a miner on the local network.
---

# axeos-axi

`axeos-axi` is a non-interactive CLI for AxeOS miners, including Bitaxe.
It prints compact TOON on stdout; `--json` on any command prints the same result as JSON (`logs --follow --json` and `watch --json` print one JSON object per line). This skill is static text; run the CLI for live miner state.

## Usage

The single-miner home view offers four next commands: `health` and `info` with the selected host, `discover`, and `--help`. `--fields` omits these hints. All commands, including writes and `skill install`, remain in `--help`.

- Name the miner with `--host <address>` or `AXEOS_HOST`. With neither, a command uses the saved host, and its result then prints `saved_host` with the address. A command takes one miner, except that the home view, `info`, `asic` (without `--chips`), `stats` (without `--samples` and `--columns`) and `firmware` accept `--host` more than once to read several miners, and `restart`, `tuning`, `fan`, `pool`, `pause` and `resume` accept it to change several miners.
- Several miners print `count`, `failed` and a table with one row per miner in the order of the flags: `host`, two key values and `error`. The default data columns are home: `hashrate,temperature`; info: `firmware,uptime_s`; asic: `frequency_actual_mhz,core_voltage_actual_mv`; stats: `sample_count,hashrate_ghs`; firmware: `version,sha256`. `--fields` selects every field of the full single-miner view or exact API field names; a default table prints one hint to request more fields. A default `stats` table adds a `state` column when a miner reports a state. JSON uses the same default columns. A miner that fails keeps its row with `error` set to `miner_read_failed`, `not_supported` or `invalid_statistics` and `null` values, and the other rows still print. Exit code `1` when any miner failed. The same host twice, or several hosts on `asic --chips`, `scoreboard`, `wifi-scan`, `logs`, `watch` or `health`, is a usage error that sends no request.
- `axeos-axi discover` finds miners on the local network and needs no host.
- `host save <address>` saves one default host in a file in the user configuration directory. It sends one `info` request and writes only when an AxeOS miner answers. `host show` prints the saved host and the path, and `host forget` removes the file. No other command writes the file. Run `host save` and `host forget` only when the owner asks for it; `--host` needs no file.
- A result with `saved_host` came from the saved host. Check that it is the miner the task names before a write with `--confirm`.
- Read commands: no command (home view), `info`, `asic`, `stats`, `firmware`, `scoreboard`, `wifi-scan` (experimental), `logs`, `health`, `watch`.
- `asic --chips` prints one row per ASIC chip: `chip` (index from 0), `hashrate` (GH/s), `error_count` (the raw error register count of the chip) and `domains` (GH/s of each hash domain). It sends one `info` request, takes one miner, and `--fields` selects row columns. It gives no verdict. When the miner sends no `hashrateMonitor`, it prints `count: 0` and a `state` with the reason, exit code `0`.
- `watch --for <seconds>` is a bounded live view of one miner: it prints one row every `--interval` seconds (default 5) with the values of the home view and ends by itself, at most after 300 seconds. Use it to see a value change; for one reading use the home view.
- `wifi-scan` can crash and restart the miner on firmware without bitaxeorg/ESP-Miner#2029. Pass `--experimental` only when the owner asks for the scan.
- Each read sends GET requests only. Default views are small; `--fields` selects more.
- `health` is the only command that judges the miner. It reads `info` once and prints a verdict and one row for each rule: `ok`, `degraded`, `failed`, `too_early` or `unknown`, with the value read, the limit and the reason. A rule fails below 80 % of the expected 1h hashrate, above 5 % rejected shares, a fault, overheat mode, paused mining, the fallback pool, or a fan at 0 rpm while the miner hashes. A degraded rule is below 90 % of the expected 1h hashrate, above 2 % rejected shares, chip temperature at 70 C (ok again below 67 C), regulator temperature at 90 C (ok again below 87 C), or a manual fan at 100 %. On one read the command applies the enter limit. It stores no frequency, so frequency back is not judged; the limit text states that clear. Performance rules wait for 10 minutes of uptime, and `rejected_shares` also waits for the first share. A second fan is not judged. A failed rule wins over a degraded rule, and a degraded rule wins over an unknown rule. A miner with an `unknown` rule and no failed or degraded rule gets the verdict `unknown`, never `healthy`.
- `firmware --check-release` compares the miner firmware version with the newest GitHub release (`up_to_date`, `update_available`, `newer_than_release` or `unknown`). It is the one request that leaves the local network, runs only with this flag, sends no value from the miner and downloads nothing. It takes one miner and works also when the miner has no checksum path. Run it only when the task needs the comparison.
- Run `axeos-axi <command> --help` for the flags of one command.
- `setup install|check|uninstall --agent claude|codex|opencode|all` installs, inspects or removes an opt-in session hook, and `uninstall` removes only the hooks whose command carries the session marker text `axeos-axi-session-hook`; hooks of other tools stay unchanged. For `codex`, `install` also ensures `[features].hooks = true` in `~/.codex/config.toml` (nothing else in that file changes, and `uninstall` leaves it), and `check` reports it as `codex_hooks_feature`. The hook names `axeos-axi` when `PATH` resolves it to the running executable, else its absolute path. A repeated `install` with the same content writes nothing and reports `unchanged`. `check` prints `stale` when the program that the hook names no longer exists, and `install` replaces it; a `missing` or `stale` state comes with the help line `axeos-axi setup install --agent <agent>`. Run it only when the owner asks for it. The hook runs `session dashboard` at the start of each agent session. That command prints the hashrate, temperature, power and firmware version of the miner from the saved host (`host save`), then command hints. It sends one `info` request with a 1 second timeout, and none without a host. It prints no pool user, address, hostname, MAC address or Wi-Fi name. A miner that does not answer gives the line `miner: not reachable`. It always exits with `0`.

## Writes need `--confirm`

- `restart`, `tuning`, `fan`, `pool`, `pause` and `resume` change the miner.
- `pause` stops the ASIC from hashing, and `resume` starts it again. The miner keeps the paused state in memory only, so a restart also resumes mining; `info` reports it as `miningPaused`. Firmware older than v2.14.0 answers `not_supported`.
- Without `--confirm` each one sends no write request. It prints the present value, the new value and the command that performs the change.
- With `--confirm` each one sends exactly one request for each miner.
- Show the preview to the owner before you run the command with `--confirm`.
- `tuning` accepts only the frequency and core voltage values that the miner lists. The word `default` in place of a value is the default that the miner reports, and the preview prints its number.
- `fan` sets the automatic fan mode (`--auto`), the temperature target (`--target`, 35 to 66) and the minimum fan speed (`--min-speed`, 0 to 99). After an overheat the firmware leaves the fan in manual mode at 100 %, and `--auto` sets automatic mode again. No flag selects manual mode, so say before `--confirm` that this tool cannot reverse `--auto` on a miner in manual mode.
- `restart`, `tuning`, `fan`, `pool`, `pause` and `resume` with `--host` more than once change several miners. Name each miner; no flag takes the hosts from `discover`.
- `tuning` takes one value for all named miners; `default` is for each miner its own default. When the list of one miner lacks the value, no miner is changed, and the row of that miner has `value_not_allowed` and, in `allowed`, its list.
- Such a call first reads `info` of each miner, and `tuning` also reads `asic`. Without `--confirm` it prints one row per miner with the present value, the new value and `changes`, and it sends no write request.
- With `--confirm`, when a miner fails that check, no write request goes to any miner. Else the miners get the request one after the other, and the first failed write stops the call.
- Each row has a `result`: `changed`, `failed` or `not_attempted`. Exit code `0` only when each result is `changed`.
- The tool does not set a changed miner back by itself. For `pool`, `tuning`, `fan`, `pause` and `resume`, the column `restore` has the command that sets the previous values of that one miner again; the preview of `pause`, `resume` and `fan` has this column too. A restart has no reverse.
- Firmware v2.15.3 reports the pool values from before a write on the next read, and the stored values are the new ones; a successful `pool` result and a several-miner result with a changed miner say so in `note`, a `pool_unconfirmed` result says so in `help`, and `pool_failed` and `pool_not_sent` do not say so because no write was stored. A second `pool` call directly after the first reads those old values, so its preview and its restore command can show the value from before the first write, and it sends the old complete record, so it sets the first change back. The restore command that the first call printed is the correct one.

## Private values

- Private values print only on request: the pool user (`--show-user` on `pool`), log lines with the pool user, MAC, Wi-Fi name, payout address and block template unchanged (`--show-private` with `logs --lines` or `logs --follow`), and the API fields `stratumUser`, `fallbackStratumUser`, `pools`, `ssid` and `macAddr` through `--fields`.
- Do not request them unless the task needs them. Do not copy them into shared text.

## Exit codes

- `0` success, `1` request or output error, `2` usage error.
- `health` only: `3` for an unhealthy miner, so a failed read (`1`) and an unhealthy miner stay distinct. `4` for a degraded miner, so a warning stays distinct from both. The verdict `unknown` exits with `1`.

## Help output

<!-- axeos-axi-help:begin -->
command: home
description: Live mining health
commands: "info, asic, stats, firmware, scoreboard, wifi-scan, logs, health, discover, watch, restart, tuning, fan, pool, pause, resume, host, skill, setup, session; axeos-axi <command> --help; discover finds miners without --host; restart, tuning, fan, pool, pause and resume change the miner and send no write request without --confirm; host save stores a default host in one file, and no other command writes that file; skill install writes the agent skill file and needs no host; setup install writes the opt-in session hook of an agent"
flags:
  host: "--host <address>; without it AXEOS_HOST, then the saved host (axeos-axi host --help), and the result then prints saved_host; one of the three is required; HTTP unless a scheme is supplied; repeat --host to read several miners in one call (see several_miners); AXEOS_HOST and the saved host name one miner"
  fields: "--fields <name,...>; default compact view; replaces data fields; accepts view fields and exact API field names; fields the firmware sends only on a condition print null when absent"
  json: "--json; prints the result as one JSON document with the same fields, values and help lines; errors as one JSON object with code, message and help; the exit code is unchanged"
  help: "--help; no network request"
  version: "-v, -V, --version; bare version, or with --json one object {\"version\":\"...\"}; no network request"
several_miners: "with --host given more than once: prints count, failed and miners, a table with one row per miner in the order of the flags; the default columns are host, two key values and error; --fields replaces the data columns; a value the miner does not send is null; a miner that fails has its row with the error code (miner_read_failed, not_supported, invalid_statistics) in error and null in the value columns, and the other miners still print; exit code 1 when any miner failed, 2 for a usage error; the miners are read at the same time, each with the timeout below, and each gets the requests of a single-host call; the same host twice is a usage error and no request is sent; accepted by the home view, info, asic without --chips, stats without --samples and --columns, and firmware; scoreboard, wifi-scan, logs, watch and health take one miner; restart, tuning, fan, pool, pause and resume accept several miners with the rules of a write (axeos-axi restart --help, axeos-axi tuning --help, axeos-axi fan --help, axeos-axi pool --help, axeos-axi pause --help, axeos-axi resume --help); default columns: host,hashrate,temperature,error"
timeout_s: 4
view_fields: "hostname,model,firmware,hashrate,temperature,power_w,efficiency,fan,pool,pool_connection,pool_fallback,shares,best_difficulty,uptime_s,overheat,paused"
conditional_fields: "power_fault,hardware_fault,blockHeight,scriptsig,networkDifficulty,coinbaseValueTotalSatoshis,coinbaseValueUserSatoshis,blockSignals,coinbaseOutputs,hashrateMonitor,mdnsHostname"
private_fields: "info/home/asic: stratumUser,fallbackStratumUser,pools,ssid,macAddr are explicit opt-ins"
examples[4]: axeos-axi --host 192.0.2.10,"axeos-axi --host 192.0.2.10 --fields hashrate,temperature,power_w",axeos-axi --help,axeos-axi --host 192.0.2.10 --host 192.0.2.11
<!-- axeos-axi-help:end -->
