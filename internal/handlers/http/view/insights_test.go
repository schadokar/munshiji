package view

import (
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// T-91.6: a missed "at most" target reads "Above target", a missed "at least" one "Short"; the status class is the same.
func TestInsightRatioWording_T91_6(t *testing.T) {
	a := models.Assumptions{EmergencyMonthsMin: 6, EmergencyMonthsIdeal: 12, EMIIncomeMaxBP: 3000, SavingsRateMinBP: 2000, DebtAssetsMaxBP: 4000}
	in := models.Insights{
		EMIIncome:   models.Ratio{Value: 4000, Target: 3000, Part: 4000000, Whole: 10000000},
		SavingsRate: models.Ratio{Value: 1000, Target: 2000},
		DebtAssets:  models.Ratio{Value: 6000, Target: 4000},
	}
	got := map[string]InsightRatio{}
	for _, c := range NewInsights(in, a).Ratios {
		got[c.ID] = c
	}
	for id, want := range map[string]string{"emi": "! Above target · target ≤ 30%", "debt": "! Above target · target ≤ 40%", "savings": "! Short · target ≥ 20%"} {
		if got[id].Text != want || got[id].Status != "short" {
			t.Errorf("%s = %q (%s), want %q", id, got[id].Text, got[id].Status, want)
		}
	}
	in.DebtAssets = models.Ratio{Value: 4000, Target: 4000, OK: true} // exactly at the limit
	for _, c := range NewInsights(in, a).Ratios {
		if c.ID == "debt" && c.Text != "✓ OK · target ≤ 40%" {
			t.Errorf("at the limit = %q", c.Text)
		}
	}
}
