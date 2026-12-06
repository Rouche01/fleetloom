package beszel

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/Rouche01/fleetloom/internal/telemetry"
)

// StatsBlob is the Beszel system.Stats JSON shape we care about for enrichment.
// Field names are pinned behind fixtures because the Hub API may shift.
type StatsBlob struct {
	LoadAvg     []float64 `json:"la"`
	MemGB       float64   `json:"m"`  // total memory GiB (legacy)
	MemUsedGB   float64   `json:"mu"` // used GiB (legacy)
	MemPct      float64   `json:"mp"`
	DiskTotalGB float64   `json:"d"`
	DiskUsedGB  float64   `json:"du"`
	DiskPct     float64   `json:"dp"`
	MemBytes    []uint64  `json:"mem"` // [total, used, buff/cache, zfs arc] bytes
}

const defaultWindowLabel = "15m"

// PatchFromStatRecords averages load over the window and prefers latest memory/disk.
// Returns an empty patch (Samples=0) when records is empty.
func PatchFromStatRecords(systemID string, records []StatRecord) (telemetry.Patch, error) {
	if len(records) == 0 {
		return telemetry.Patch{SystemID: systemID, Window: defaultWindowLabel}, nil
	}

	var (
		sum1, sum5, sum15       float64
		nLoad1, nLoad5, nLoad15 int
		blobs                   []StatsBlob
	)
	for i, rec := range records {
		var blob StatsBlob
		if len(rec.Stats) == 0 {
			continue
		}
		if err := json.Unmarshal(rec.Stats, &blob); err != nil {
			return telemetry.Patch{}, fmt.Errorf("beszel stats[%d]: %w", i, err)
		}
		blobs = append(blobs, blob)
		if len(blob.LoadAvg) > 0 {
			sum1 += blob.LoadAvg[0]
			nLoad1++
		}
		if len(blob.LoadAvg) > 1 {
			sum5 += blob.LoadAvg[1]
			nLoad5++
		}
		if len(blob.LoadAvg) > 2 {
			sum15 += blob.LoadAvg[2]
			nLoad15++
		}
	}
	if len(blobs) == 0 {
		return telemetry.Patch{SystemID: systemID, Window: defaultWindowLabel}, nil
	}

	patch := telemetry.Patch{
		Samples:  len(blobs),
		Window:   defaultWindowLabel,
		SystemID: systemID,
	}
	if nLoad1 > 0 {
		v := sum1 / float64(nLoad1)
		patch.Load1 = &v
	}
	if nLoad5 > 0 {
		v := sum5 / float64(nLoad5)
		patch.Load5 = &v
	}
	if nLoad15 > 0 {
		v := sum15 / float64(nLoad15)
		patch.Load15 = &v
	}

	// Prefer newest sample for memory/disk (records are newest-first from the client).
	latest := blobs[0]
	if total, used, avail, ok := memoryFromBlob(latest); ok {
		patch.MemoryTotalMB = &total
		patch.MemoryUsedMB = &used
		patch.MemoryAvailMB = &avail
	}
	if freeGB, usedPct, ok := diskFromBlob(latest); ok {
		patch.DiskFreeGB = &freeGB
		patch.DiskUsedPercent = &usedPct
	}
	return patch, nil
}

func memoryFromBlob(b StatsBlob) (totalMB, usedMB, availMB int64, ok bool) {
	if len(b.MemBytes) >= 2 && b.MemBytes[0] > 0 {
		totalMB = int64(b.MemBytes[0] / (1024 * 1024))
		usedMB = int64(b.MemBytes[1] / (1024 * 1024))
		if totalMB <= 0 {
			return 0, 0, 0, false
		}
		avail := totalMB - usedMB
		if avail < 0 {
			avail = 0
		}
		if avail > totalMB {
			avail = totalMB
		}
		return totalMB, usedMB, avail, true
	}
	if b.MemGB <= 0 {
		return 0, 0, 0, false
	}
	totalMB = int64(math.Round(b.MemGB * 1024))
	usedMB = int64(math.Round(b.MemUsedGB * 1024))
	availGB := b.MemGB - b.MemUsedGB
	if availGB < 0 && b.MemPct > 0 && b.MemPct <= 100 {
		availGB = b.MemGB * (100 - b.MemPct) / 100
	}
	if availGB < 0 {
		availGB = 0
	}
	availMB = int64(math.Round(availGB * 1024))
	if availMB > totalMB {
		availMB = totalMB
	}
	return totalMB, usedMB, availMB, true
}

func diskFromBlob(b StatsBlob) (freeGB, usedPct float64, ok bool) {
	if b.DiskTotalGB <= 0 && b.DiskPct <= 0 {
		return 0, 0, false
	}
	usedPct = b.DiskPct
	if b.DiskTotalGB > 0 {
		freeGB = b.DiskTotalGB - b.DiskUsedGB
		if freeGB < 0 {
			freeGB = 0
		}
		if usedPct <= 0 && b.DiskTotalGB > 0 {
			usedPct = (b.DiskUsedGB / b.DiskTotalGB) * 100
		}
		return freeGB, usedPct, true
	}
	return 0, usedPct, usedPct > 0
}
