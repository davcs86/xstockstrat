package backfill

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

const (
	outcomeFailed     = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_FAILED
	outcomeIncomplete = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_INCOMPLETE
	outcomeSkipped    = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_SKIPPED
	outcomeEmpty      = commonv1.BackfillSymbolOutcome_BACKFILL_SYMBOL_OUTCOME_EMPTY
)

var outcomePrecedence = map[string]int{
	strconv.Itoa(int(outcomeEmpty)):      1,
	strconv.Itoa(int(outcomeSkipped)):    2,
	strconv.Itoa(int(outcomeIncomplete)): 3,
	strconv.Itoa(int(outcomeFailed)):     4,
}

// symbolEntries maps a symbol to its {"outcome", "reason"} entry, in insertion order.
type symbolEntries struct{ *pycompat.Object }

func newSymbolEntries() symbolEntries { return symbolEntries{pycompat.NewObject()} }

func (e symbolEntries) set(symbol string, outcome commonv1.BackfillSymbolOutcome, reason string) {
	entry := pycompat.NewObject()
	entry.Set("outcome", pycompat.Int(strconv.Itoa(int(outcome))))
	entry.Set("reason", reason)
	e.Set(symbol, entry)
}

// attemptResponse is what BackfillBars and BackfillFundamentals responses share.
type attemptResponse interface {
	GetSymbolResults() []*commonv1.BackfillSymbolResult
	GetFailedSymbols() []string
}

// recordResponse replaces the entries of every symbol one attempt was sent.
func (e symbolEntries) recordResponse(sent []string, resp attemptResponse) {
	for _, s := range sent {
		e.Delete(s)
	}
	for _, r := range resp.GetSymbolResults() {
		e.set(r.GetSymbol(), r.GetOutcome(), r.GetReason())
	}
	for _, s := range resp.GetFailedSymbols() {
		if !e.Has(s) {
			e.set(s, outcomeFailed, "")
		}
	}
}

func (e symbolEntries) recordError(sent []string, err error) {
	for _, s := range sent {
		e.Delete(s)
	}
	for _, s := range sent {
		e.set(s, outcomeFailed, err.Error())
	}
}

// decodeResults reads a stored symbol_results value; empty text is no results.
func decodeResults(stored string) (*pycompat.Object, error) {
	if stored == "" {
		return pycompat.NewObject(), nil
	}
	v, err := pycompat.DecodeJSON(stored)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*pycompat.Object)
	if !ok {
		return nil, fmt.Errorf("symbol_results is a %T, not an object", v)
	}
	return o, nil
}

// mergeResults reduces the per-chunk entries to one per symbol, FAILED > INCOMPLETE > SKIPPED >
// EMPTY. On a tie the first chunk key in stored order wins.
func mergeResults(results *pycompat.Object) ([]*commonv1.BackfillSymbolResult, error) {
	best := map[string]*pycompat.Object{}
	rank := map[string]int{}
	for _, chunk := range results.Keys() {
		entries, ok := results.Get(chunk).(*pycompat.Object)
		if !ok {
			return nil, fmt.Errorf("symbol_results[%s] is not an object", chunk)
		}
		for _, symbol := range entries.Keys() {
			entry, ok := entries.Get(symbol).(*pycompat.Object)
			if !ok || !entry.Has("outcome") {
				return nil, fmt.Errorf("symbol_results[%s][%s] has no outcome", chunk, symbol)
			}
			outcome, _ := entry.Get("outcome").(pycompat.Int)
			if r := outcomePrecedence[string(outcome)]; best[symbol] == nil || r > rank[symbol] {
				best[symbol], rank[symbol] = entry, r
			}
		}
	}
	symbols := make([]string, 0, len(best))
	for s := range best {
		symbols = append(symbols, s)
	}
	slices.Sort(symbols)
	out := make([]*commonv1.BackfillSymbolResult, len(symbols))
	for i, s := range symbols {
		outcome, isInt := best[s].Get("outcome").(pycompat.Int)
		reason, isText := best[s].Get("reason").(string)
		n, err := strconv.ParseInt(string(outcome), 10, 64)
		if !isInt || !isText || err != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return nil, fmt.Errorf("symbol_results entry for %s is malformed", s)
		}
		out[i] = &commonv1.BackfillSymbolResult{Symbol: s, Outcome: commonv1.BackfillSymbolOutcome(n), Reason: reason}
	}
	return out, nil
}
