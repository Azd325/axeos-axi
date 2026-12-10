package app

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/Azd325/axeos-axi/internal/axeos"
	"github.com/Azd325/axeos-axi/internal/output"
)

var chipFields = []string{"chip", "hashrate", "error_count", "domains"}

const (
	chipsHelp = "--chips; one row per ASIC chip from hashrateMonitor.asics, with the columns chip (index from 0), hashrate (GH/s), error_count (the raw error register count of the chip) and domains (GH/s of each hash domain); --fields replaces the row columns; sends one GET /api/system/info and does not read /api/system/asic; a miner without hashrateMonitor, which AxeOS sends only while its hashrate monitor runs, gives count 0 and a state with exit code 0; one miner"

	noHashrateMonitor = "0 ASIC chips reported: the miner sends no hashrateMonitor, which AxeOS sends only while its hashrate monitor runs"
	noMonitoredChips  = "0 ASIC chips reported: the hashrateMonitor of the miner lists no chip"
)

// Source: bitaxeorg/ESP-Miner tag v2.15.3, system_api_add_hashrate_monitor in
// main/http_server/system_api_json.c.
func monitoredChips(info map[string]any) ([]map[string]any, error) {
	monitor, ok := info["hashrateMonitor"].(map[string]any)
	if !ok {
		return nil, errors.New("hashrateMonitor is not an object")
	}
	asics, ok := monitor["asics"].([]any)
	if !ok {
		return nil, errors.New("hashrateMonitor lacks the list of chips")
	}
	chips := make([]map[string]any, len(asics))
	for i, entry := range asics {
		chip, ok := entry.(map[string]any)
		if !ok {
			return nil, errors.New("hashrateMonitor contains a chip that is not an object")
		}
		chips[i] = chip
	}
	return chips, nil
}

func asicChips(ctx context.Context, client *axeos.Client, opts options, stdout io.Writer) int {
	columns := chipFields
	if len(opts.fields) != 0 {
		columns = opts.fields
	}
	for _, name := range columns {
		if !slices.Contains(chipFields, name) {
			return failure(stdout, 2, "unknown_field", "unknown field "+name, runHint("axeos-axi asic --help", "for the help page")+"; valid fields with --chips: "+strings.Join(chipFields, ","))
		}
	}
	info, err := client.Get(ctx, "info")
	if err != nil {
		return failure(stdout, 1, "miner_read_failed", err.Error(), minerReadHelp(err))
	}
	empty := func(state string) int {
		return write(stdout, output.Object{{Name: "count", Value: 0}, {Name: "state", Value: state}})
	}
	if info["hashrateMonitor"] == nil {
		return empty(noHashrateMonitor)
	}
	chips, err := monitoredChips(info)
	if err != nil {
		return failure(stdout, 1, "invalid_hashrate_monitor", err.Error(), "check AxeOS system info API compatibility")
	}
	if len(chips) == 0 {
		return empty(noMonitoredChips)
	}
	rows := make([]any, len(chips))
	for i, chip := range chips {
		values := map[string]any{"chip": i, "hashrate": chip["total"], "error_count": chip["errorCount"], "domains": chip["domains"]}
		row := make(output.Object, len(columns))
		for j, name := range columns {
			row[j] = output.Field{Name: name, Value: values[name]}
		}
		rows[i] = row
	}
	return write(stdout, output.Object{{Name: "count", Value: len(rows)}, {Name: "chips", Value: rows}})
}
