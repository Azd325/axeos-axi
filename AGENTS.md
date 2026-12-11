# Agent guide

axeos-axi is an independent, agent-ergonomic CLI for reading an AxeOS Bitcoin miner, restarting it, pausing and resuming its mining, tuning it, setting its fan and setting its pools. Its reads are GET requests for a home view, `info`, `asic`, `stats`, `firmware`, `scoreboard`, `wifi-scan` (experimental, runs only with `--experimental`), `logs` and `watch`, and mDNS queries for `discover`. Its writes are `restart`, one POST request for each miner, `tuning`, one PATCH request for each miner for frequency and core voltage, `fan`, one PATCH request for each miner for the automatic fan mode, the temperature target and the minimum fan speed, and `pool`, one PATCH request for each miner for the URL, port and user of the primary and the fallback pool, and `pause` and `resume`, one POST request for each miner; each is sent only with `--confirm`.

- Build and run: `bin/axeos-axi`, which builds `./cmd/axeos-axi` into `bin/.axeos-axi`; `go build -o bin/axeos-axi` fails with `build output "bin/axeos-axi" already exists and is not an object file`, because Go refuses to overwrite the tracked launcher
- Test: `go test ./...`
- Lint: `nix develop --no-pure-eval --command check`
- Test data and default output carry no private identifiers.

Read VISION.md before changing command behavior.
