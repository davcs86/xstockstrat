package rules

import (
	"math"
	"slices"
	"strings"

	"github.com/xstockstrat/config/internal/jsvalue"
)

// crossKeyRule keeps one deadline strictly above others (PLAT-13). Every member needs a ScalarBounds
// row, so a written value is finite by the time a rule sees it.
type crossKeyRule struct {
	greater string
	lesser  []string
}

var crossKeyRules = []crossKeyRule{
	{
		greater: "portfolio.marketdata.quote_timeout_ms",
		lesser:  []string{"marketdata.quotes.batch_timeout_ms", "marketdata.quotes.mark_timeout_ms"},
	},
	{
		greater: "analysis.opportunity.live_enrich_timeout_ms",
		lesser:  []string{"marketdata.price.batch_timeout_ms"},
	},
}

// Siblings are the keys whose stored values a global write to fqn is compared with.
func Siblings(fqn string) []string {
	var siblings []string
	for _, rule := range crossKeyRules {
		related := []string{rule.greater}
		if rule.greater == fqn {
			related = rule.lesser
		} else if !slices.Contains(rule.lesser, fqn) {
			continue
		}
		for _, key := range related {
			if !slices.Contains(siblings, key) {
				siblings = append(siblings, key)
			}
		}
	}
	return siblings
}

// OrderingViolation is why value may not be written to fqn beside the stored siblings, or "".
func OrderingViolation(fqn string, value float64, stored map[string]float64) string {
	number := jsvalue.FormatNumber
	for _, rule := range crossKeyRules {
		if rule.greater == fqn {
			var violating, described []string
			floor := math.Inf(-1)
			for _, key := range rule.lesser {
				if s, ok := stored[key]; ok && value <= s {
					violating = append(violating, key)
					described = append(described, key+" (stored: "+number(s)+")")
					floor = max(floor, s)
				}
			}
			if len(violating) == 0 {
				continue
			}
			remedy := "raise " + fqn + " above " + number(floor)
			if len(violating) == 1 {
				remedy += ", or lower " + violating[0] + " below " + number(value) + " first"
			}
			return fqn + " (" + number(value) + ") must be greater than " + strings.Join(described, " and ") +
				" — cross-key deadline ordering. Remedy: " + remedy
		}
		if !slices.Contains(rule.lesser, fqn) {
			continue
		}
		if s, ok := stored[rule.greater]; ok && s <= value {
			return fqn + " (" + number(value) + ") must be less than " + rule.greater + " (stored: " + number(s) +
				") — cross-key deadline ordering. Remedy: raise " + rule.greater + " above " + number(value) + " first"
		}
	}
	return ""
}
