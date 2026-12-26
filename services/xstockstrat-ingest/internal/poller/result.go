// Package poller runs the mcp_client signal sources: it calls each source's MCP tool on a schedule and
// ingests the signals the tool returns.
package poller

import (
	"errors"
	"slices"

	"github.com/xstockstrat/ingest/internal/pycompat"
)

// Result is the part of an MCP tool result a poll reads.
type Result struct {
	Structured *pycompat.Object
	// Text is the first content block's text; "" when there is none.
	Text string
}

// items returns the tool's signal list: from the structured content, else from the first text block.
// Malformed items are left to extract.
func (r Result) items() ([]any, error) {
	if r.Structured != nil {
		return signalList(r.Structured)
	}
	if r.Text == "" {
		return nil, nil
	}
	v, err := pycompat.DecodeJSON(r.Text)
	if err != nil {
		return nil, err
	}
	switch v := v.(type) {
	case []any:
		return v, nil
	case *pycompat.Object:
		return signalList(v)
	}
	return []any{v}, nil
}

// signalList picks an object's signal list: "signals", else its only non-empty list of objects, else
// the object itself is one signal. An envelope whose lists are all empty holds none.
func signalList(o *pycompat.Object) ([]any, error) {
	if list, ok := o.Get("signals").([]any); ok {
		return list, nil
	}
	var candidates []string
	lists, filled := 0, 0
	for _, k := range o.Keys() {
		list, ok := o.Get(k).([]any)
		if !ok {
			continue
		}
		lists++
		if len(list) == 0 {
			continue
		}
		filled++
		if !slices.ContainsFunc(list, func(v any) bool { _, isObject := v.(*pycompat.Object); return !isObject }) {
			candidates = append(candidates, k)
		}
	}
	switch {
	case len(candidates) == 1:
		return o.Get(candidates[0]).([]any), nil
	case len(candidates) > 1:
		slices.Sort(candidates)
		return nil, errors.New("ambiguous result: multiple candidate lists " + pycompat.ReprList(candidates))
	case lists > 0 && filled == 0 && !o.Has("symbol"):
		return nil, nil
	}
	return []any{o}, nil
}
