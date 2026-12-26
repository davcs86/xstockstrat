// Package backfill plans and runs historical backfill jobs. Its row types carry no proto message:
// the conversions beside them are the only place the two meet (INGEST-1).
package backfill

import "time"

// Chunk is one unit of work sent to marketdata.
type Chunk struct {
	ID      string
	Symbols []string
	Start   time.Time
	End     time.Time
}

const day = 24 * time.Hour

// maxWindowDays spans years 1-9999; a larger window is the whole range (FR-10(m)).
const maxWindowDays = 3_652_059

// weekdays counts Monday-Friday steps of 24 h in [start, end): a trading-day estimate without holidays.
func weekdays(start, end time.Time) int {
	n := 0
	for cur := start.UTC(); cur.Before(end); cur = cur.Add(day) {
		if wd := cur.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n++
		}
	}
	return n
}

func barsPerSymbol(start, end time.Time) int { return max(1, weekdays(start, end)) }

// PlanChunks splits the range into windows, then batches symbols so that a chunk's estimated bar
// count stays within maxBars.
func PlanChunks(symbols []string, start, end time.Time, windowDays, maxBars int) []Chunk {
	windowDays = min(max(1, windowDays), maxWindowDays)
	var chunks []Chunk
	for cur := start; cur.Before(end); {
		windowEnd := cur.UTC().AddDate(0, 0, windowDays)
		if windowEnd.After(end) {
			windowEnd = end
		}
		batch := max(1, max(1, maxBars)/barsPerSymbol(cur, windowEnd))
		for i := 0; i < len(symbols); i += batch {
			chunks = append(chunks, Chunk{Symbols: symbols[i:min(i+batch, len(symbols))], Start: cur, End: windowEnd})
		}
		cur = windowEnd
	}
	return chunks
}

// EstimateBars is the job's bars_total denominator.
func EstimateBars(chunks []Chunk) int64 {
	var total int64
	for _, c := range chunks {
		total += int64(len(c.Symbols)) * int64(barsPerSymbol(c.Start, c.End))
	}
	return total
}
