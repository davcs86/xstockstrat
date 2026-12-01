package edgar

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/xstockstrat/marketdata/internal/source"
)

// --- feature 377: us-gaap ProfitLoss / equity-including-NCI fallback tags ---

const nciEquityTag = "StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest"

func fbFlow(tag, start, end string, val float64) synFact {
	return synFact{taxonomy: "us-gaap", tag: tag, unit: "USD", start: start, end: end, val: val}
}

func fbInst(tag, end string, val float64) synFact {
	return synFact{taxonomy: "us-gaap", tag: tag, unit: "USD", end: end, val: val}
}

func assertROENear(t *testing.T, p source.HistoricalFundamentalsPeriod, want float64, ac string) {
	t.Helper()
	if p.ROE == nil {
		t.Fatalf("%s: period ending %s roe nil, want %v", ac, day(p.PeriodEnd), want)
	}
	if math.Abs(*p.ROE-want) > 1e-12 {
		t.Fatalf("%s: period ending %s roe = %v, want %v", ac, day(p.PeriodEnd), *p.ROE, want)
	}
}

// @AC-1 (AVGO shape): a ProfitLoss-only quarter reports net_income.
func TestFallback_ProfitLossOnlyQuarter_NetIncome_AC1_feature377(t *testing.T) {
	d := deriveSyn(t, synFiling{accn: "avgo-q3", form: "10-Q", filed: "2026-09-10", facts: []synFact{
		fbFlow("ProfitLoss", "2026-05-04", "2026-08-02", 5e9),
		fbInst("Assets", "2026-08-02", 1e11),
	}})
	p := periodEnding(t, d.Periods, periodQuarterly, "2026-08-02")
	if got, ok := p.ExtraMetrics["net_income"]; !ok || got != 5e9 {
		t.Fatalf("@AC-1: net_income = %v (present %v), want 5e9 from ProfitLoss", got, ok)
	}
}

// @AC-2 (JEF shape): NetIncomeLoss beats ProfitLoss at the same quarter of one filing.
func TestFallback_NetIncomeLossWinsSameQuarter_AC2_feature377(t *testing.T) {
	for i := 0; i < 20; i++ {
		d := deriveSyn(t, synFiling{accn: "jef-q2", form: "10-Q", filed: "2023-07-10", facts: []synFact{
			fbFlow("NetIncomeLoss", "2023-03-01", "2023-05-31", 150e6),
			fbFlow("ProfitLoss", "2023-03-01", "2023-05-31", 160e6),
			fbInst("Assets", "2023-05-31", 6e10),
		}})
		if got := periodEnding(t, d.Periods, periodQuarterly, "2023-05-31").ExtraMetrics["net_income"]; got != 150e6 {
			t.Fatalf("@AC-2 run %d: net_income = %v, want NetIncomeLoss 150e6", i, got)
		}
	}
}

// @AC-3 (CARR shape): an equity-including-NCI-only balance sheet reports stockholders_equity.
func TestFallback_EquityIncludingNCIOnly_Equity_AC3_feature377(t *testing.T) {
	p := opQ3(t, map[string][]map[string]any{nciEquityTag: {opInst("2026-09-30", 15e9)}})
	if got := p.ExtraMetrics["stockholders_equity"]; got != 15e9 {
		t.Fatalf("@AC-3: stockholders_equity = %v, want 15e9", got)
	}
}

// @AC-4 (HSY shape): StockholdersEquity beats the NCI-inclusive tag at the same date.
func TestFallback_StockholdersEquityWinsSameDate_AC4_feature377(t *testing.T) {
	for i := 0; i < 20; i++ {
		d := deriveSyn(t, synFiling{accn: "hsy-fy", form: "10-K", filed: "2026-02-20", facts: []synFact{
			fbInst("StockholdersEquity", "2025-12-31", 4.6e9),
			fbInst(nciEquityTag, "2025-12-31", 4.65e9),
		}})
		if got := periodEnding(t, d.Periods, periodAnnual, "2025-12-31").ExtraMetrics["stockholders_equity"]; got != 4.6e9 {
			t.Fatalf("@AC-4 run %d: stockholders_equity = %v, want StockholdersEquity 4.6e9", i, got)
		}
	}
}

// @AC-5 (AVGO shape): four ProfitLoss quarters over NCI-inclusive equity → TTM roe 20e9 / 80e9.
func TestFallback_BothFallbacks_TTMROE_AC5_feature377(t *testing.T) {
	d := deriveSyn(t,
		synFiling{accn: "avgo-a", form: "10-Q", filed: "2025-12-10", facts: []synFact{fbFlow("ProfitLoss", "2025-08-04", "2025-11-02", 5e9)}},
		synFiling{accn: "avgo-b", form: "10-Q", filed: "2026-03-10", facts: []synFact{fbFlow("ProfitLoss", "2025-11-03", "2026-02-01", 5e9)}},
		synFiling{accn: "avgo-c", form: "10-Q", filed: "2026-06-10", facts: []synFact{fbFlow("ProfitLoss", "2026-02-02", "2026-05-03", 5e9)}},
		synFiling{accn: "avgo-d", form: "10-Q", filed: "2026-09-10", facts: []synFact{
			fbFlow("ProfitLoss", "2026-05-04", "2026-08-02", 5e9),
			fbInst(nciEquityTag, "2026-08-02", 80e9),
		}},
	)
	assertROENear(t, periodEnding(t, d.Periods, periodQuarterly, "2026-08-02"), 0.25, "@AC-5")
}

// @AC-6 (BMO shape): ifrs-full ProfitLoss is not read; the CAD period exists without NI/equity/roe.
func TestFallback_IFRSOnlyFiler_NoNetIncomeEquityROE_AC6_feature377(t *testing.T) {
	bmo := synFiling{accn: "bmo-q3", form: "6-K", filed: "2026-08-26", facts: []synFact{
		{taxonomy: "ifrs-full", tag: "Assets", unit: "CAD", end: "2026-07-31", val: 1.4e12},
		{taxonomy: "ifrs-full", tag: "ProfitLoss", unit: "CAD", start: "2026-05-01", end: "2026-07-31", val: 2e9},
	}}
	p := periodEnding(t, deriveSyn(t, bmo).Periods, periodQuarterly, "2026-07-31")
	if p.Currency != "CAD" {
		t.Fatalf("@AC-6: currency = %q, want CAD", p.Currency)
	}
	for _, k := range []string{"net_income", "stockholders_equity"} {
		if v, ok := p.ExtraMetrics[k]; ok {
			t.Fatalf("@AC-6: %s = %v, want absent", k, v)
		}
	}
	if p.ROE != nil {
		t.Fatalf("@AC-6: roe = %v, want nil", *p.ROE)
	}

	b, err := json.Marshal(synCF(bmo))
	if err != nil {
		t.Fatal(err)
	}
	var cf companyFacts
	if err := json.Unmarshal(b, &cf); err != nil {
		t.Fatal(err)
	}
	filings, niFacts := collectFilings(cf)
	if len(niFacts) != 0 {
		t.Fatalf("@AC-6: %d net-income facts collected from ifrs-full, want 0", len(niFacts))
	}
	if f := filings["bmo-q3"]; f == nil {
		t.Fatal("@AC-6: filing bmo-q3 not collected")
	} else if _, ok := f.flows["net_income"]; ok {
		t.Fatal("@AC-6: bmo-q3 has a net_income flow candidate, want none")
	}
}

// @AC-7: a quarter with no accepted net-income tag gets none (nothing carried forward).
func TestFallback_NoAcceptedTag_NoNetIncome_AC7_feature377(t *testing.T) {
	d := deriveSyn(t,
		synFiling{accn: "avgo-c", form: "10-Q", filed: "2026-06-10", facts: []synFact{fbFlow("ProfitLoss", "2026-02-02", "2026-05-03", 4.8e9)}},
		synFiling{accn: "avgo-d", form: "10-Q", filed: "2026-09-10", facts: []synFact{fbInst("Assets", "2026-08-02", 1e11)}},
	)
	if v, ok := periodEnding(t, d.Periods, periodQuarterly, "2026-08-02").ExtraMetrics["net_income"]; ok {
		t.Fatalf("@AC-7: quarter ending 2026-08-02 net_income = %v, want absent", v)
	}
	if got := periodEnding(t, d.Periods, periodQuarterly, "2026-05-03").ExtraMetrics["net_income"]; got != 4.8e9 {
		t.Fatalf("@AC-7: quarter ending 2026-05-03 net_income = %v, want ProfitLoss 4.8e9", got)
	}
}

func mixedTagsQ3(t *testing.T, profitLoss float64) source.HistoricalFundamentalsPeriod {
	t.Helper()
	return opQ3(t, map[string][]map[string]any{
		"NetIncomeLoss":      {opFlow("2025-10-01", "2025-12-31", 1e9), opFlow("2026-01-01", "2026-03-31", 1e9)},
		"ProfitLoss":         {opFlow("2026-04-01", "2026-06-30", profitLoss), opFlow("2026-07-01", "2026-09-30", profitLoss)},
		"StockholdersEquity": {opInst("2026-09-30", 8e9)},
	})
}

// @AC-8: derived periods are stamped derivation version 4.
func TestFallback_PeriodsStampedVersion4_AC8_feature377(t *testing.T) {
	for _, p := range append(lyftPeriods(t), mixedTagsQ3(t, 1e9)) {
		if p.DerivationVersion != 4 {
			t.Fatalf("@AC-8: %s stamped version %d, want 4", p.FiscalPeriod, p.DerivationVersion)
		}
	}
}

// @AC-9: the TTM sums NetIncomeLoss and ProfitLoss quarters: 4e9 / 8e9. Equal quarters also give 0.5
// from two NetIncomeLoss quarters ×4/2, so the 3e9 companion (8e9 / 8e9) proves the ProfitLoss sum.
func TestFallback_TTMSumsMixedTags_AC9_feature377(t *testing.T) {
	assertROENear(t, mixedTagsQ3(t, 1e9), 0.5, "@AC-9")
	assertROENear(t, mixedTagsQ3(t, 3e9), 1.0, "@AC-9 companion")
}

// @AC-10 (CARR shape): D/E is total_debt over the NCI-inclusive equity.
func TestFallback_DebtToEquityUsesNCIEquity_AC10_feature377(t *testing.T) {
	p := opQ3(t, map[string][]map[string]any{
		"LongTermDebt": {opInst("2026-09-30", 30e9)},
		nciEquityTag:   {opInst("2026-09-30", 15e9)},
	})
	if p.DebtToEquity == nil || *p.DebtToEquity != 2.0 {
		t.Fatalf("@AC-10: debt_to_equity = %v, want 2.0", p.DebtToEquity)
	}
}

// O-4: ProfitLoss counts until a later filing reports NetIncomeLoss at the same end; then rank wins.
func TestFallback_TTMCrossFilingSwitch_RankFirst_feature377(t *testing.T) {
	d := deriveSyn(t,
		synFiling{accn: "x-a", form: "10-Q", filed: "2026-05-05", facts: []synFact{
			fbFlow("ProfitLoss", "2026-01-01", "2026-03-31", 300),
			fbInst("StockholdersEquity", "2026-03-31", 1000),
		}},
		synFiling{accn: "x-b", form: "10-Q", filed: "2026-08-05", facts: []synFact{
			fbFlow("NetIncomeLoss", "2026-01-01", "2026-03-31", 280),
			fbFlow("NetIncomeLoss", "2026-04-01", "2026-06-30", 320),
			fbInst("StockholdersEquity", "2026-06-30", 2000),
		}},
	)
	assertROENear(t, periodEnding(t, d.Periods, periodQuarterly, "2026-03-31"), 1.2, "O-4 before the switch")
	assertROENear(t, periodEnding(t, d.Periods, periodQuarterly, "2026-06-30"), 0.6, "O-4 after the switch")
}

func fy2025NIQuarters() []synFiling {
	return []synFiling{
		{accn: "q25-1", form: "10-Q", filed: "2025-05-05", facts: []synFact{fbFlow("NetIncomeLoss", "2025-01-01", "2025-03-31", 100)}},
		{accn: "q25-2", form: "10-Q", filed: "2025-08-05", facts: []synFact{fbFlow("NetIncomeLoss", "2025-04-01", "2025-06-30", 100)}},
		{accn: "q25-3", form: "10-Q", filed: "2025-11-05", facts: []synFact{fbFlow("NetIncomeLoss", "2025-07-01", "2025-09-30", 100)}},
	}
}

func q1FY2026Filing() synFiling {
	return synFiling{accn: "q1", form: "10-Q", filed: "2026-05-05", facts: []synFact{
		fbFlow("NetIncomeLoss", "2026-01-01", "2026-03-31", 100),
		fbInst("StockholdersEquity", "2026-03-31", 1000),
	}}
}

// D-3: the derived Q4 uses the primary-tag FY (500, filed later), not the earlier ProfitLoss FY (520).
func TestFallback_TTMFYAnnualPrecedence_feature377(t *testing.T) {
	filings := append(fy2025NIQuarters(),
		synFiling{accn: "k", form: "10-K", filed: "2026-02-20", facts: []synFact{
			fbFlow("ProfitLoss", "2025-01-01", "2025-12-31", 520),
			fbInst("StockholdersEquity", "2025-12-31", 1000),
		}},
		synFiling{accn: "ka", form: "10-K/A", filed: "2026-03-15", facts: []synFact{fbFlow("NetIncomeLoss", "2025-01-01", "2025-12-31", 500)}},
		q1FY2026Filing(),
	)
	assertROENear(t, periodEnding(t, deriveSyn(t, filings...).Periods, periodQuarterly, "2026-03-31"), 0.5, "D-3")
}

// D-13: a standalone ProfitLoss Q4 (250) suppresses the FY − 3Q derivation (200).
func TestFallback_StandaloneFallbackQ4BeatsDerivedQ4_feature377(t *testing.T) {
	filings := append(fy2025NIQuarters(),
		synFiling{accn: "k", form: "10-K", filed: "2026-02-20", facts: []synFact{
			fbFlow("NetIncomeLoss", "2025-01-01", "2025-12-31", 500),
			fbFlow("ProfitLoss", "2025-10-01", "2025-12-31", 250),
			fbInst("StockholdersEquity", "2025-12-31", 1000),
		}},
		q1FY2026Filing(),
	)
	assertROENear(t, periodEnding(t, deriveSyn(t, filings...).Periods, periodQuarterly, "2026-03-31"), 0.55, "D-13")
}

// withNCIEquityCopy returns JSON round-trips of cf: unchanged, and with an NCI-equity datum (val+1)
// beside every us-gaap StockholdersEquity datum.
func withNCIEquityCopy(t *testing.T, cf map[string]any) (orig, aug map[string]any) {
	t.Helper()
	b, err := json.Marshal(cf)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &orig); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &aug); err != nil {
		t.Fatal(err)
	}
	gaap := aug["facts"].(map[string]any)["us-gaap"].(map[string]any)
	units := map[string]any{}
	for unit, data := range gaap["StockholdersEquity"].(map[string]any)["units"].(map[string]any) {
		var copies []any
		for _, d := range data.([]any) {
			c := map[string]any{}
			for k, v := range d.(map[string]any) {
				c[k] = v
			}
			c["val"] = c["val"].(float64) + 1
			copies = append(copies, c)
		}
		units[unit] = copies
	}
	gaap[nciEquityTag] = map[string]any{"units": units}
	return orig, aug
}

// D-9: adding NCI-inclusive equity beside StockholdersEquity moves no period and changes no value.
func TestFallback_AnchorIdentityUnchanged_LYFT_AXP_ORCL_feature377(t *testing.T) {
	for name, cf := range map[string]map[string]any{
		"LYFT": loadFixture(t, fixtureLYFT), "ORCL": loadFixture(t, fixtureORCL), "AXP": axpFacts(),
	} {
		orig, aug := withNCIEquityCopy(t, cf)
		for i := 0; i < 5; i++ {
			want, err := newTestClientCF211(orig).DeriveHistorical(context.Background(), "AAPL")
			if err != nil {
				t.Fatal(err)
			}
			got, err := newTestClientCF211(aug).DeriveHistorical(context.Background(), "AAPL")
			if err != nil {
				t.Fatal(err)
			}
			wl, gl := identityList(want.Periods), identityList(got.Periods)
			if len(wl) != len(gl) {
				t.Fatalf("%s run %d: %d periods with NCI equity, want %d", name, i, len(gl), len(wl))
			}
			for j := range wl {
				if wl[j] != gl[j] {
					t.Fatalf("%s run %d: period %d identity %s, want %s", name, i, j, gl[j], wl[j])
				}
				w, g := want.Periods[j], got.Periods[j]
				if g.ExtraMetrics["stockholders_equity"] != w.ExtraMetrics["stockholders_equity"] {
					t.Fatalf("%s run %d %s: stockholders_equity = %v, want %v", name, i, wl[j], g.ExtraMetrics["stockholders_equity"], w.ExtraMetrics["stockholders_equity"])
				}
				if (g.ROE == nil) != (w.ROE == nil) || (g.ROE != nil && *g.ROE != *w.ROE) {
					t.Fatalf("%s run %d %s: roe = %v, want %v", name, i, wl[j], g.ROE, w.ROE)
				}
			}
			if got.SingleMetricAnchors != want.SingleMetricAnchors {
				t.Fatalf("%s run %d: SingleMetricAnchors = %d, want %d", name, i, got.SingleMetricAnchors, want.SingleMetricAnchors)
			}
		}
	}
}
