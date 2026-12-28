package view

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// InsightPart is a piece of a card's note: plain text, or a short amount with its full figure as Title.
type InsightPart struct{ Text, Title string }

func amt(v int64) InsightPart  { return InsightPart{inrShort(v), inr(v)} }
func txt(s string) InsightPart { return InsightPart{Text: s} }

// InsightRatio is one health card. Status: ok | short | empty.
type InsightRatio struct {
	ID, Label, Value, Status, Text, Tip string
	Note                                []InsightPart   // the figures behind the value; Title is the full amount
	PickLink                            bool            // empty emergency cover: link to the picker
	Targets                             []InsightTarget // emergency cover only: money each target needs
}

// InsightTarget is one emergency target: what it needs and how much is still missing.
type InsightTarget struct {
	Label     string
	Need, Gap int64
}

type InsightChange struct {
	Text, Title     string
	Has, Down, Zero bool
}

type InsightETA struct {
	Label, Text, Years string
	Reached, NoETA     bool
}

type InsightAcct struct {
	ID, Name, Owner string
	Value           int64
	Picked          bool
}

// InsightForm is the assumptions as typed: months and percent, not basis points.
type InsightForm struct{ MinMonths, IdealMonths, EMIMax, SavingsMin, DebtMax, Inflation, Return string }

// InsightChart is the projection chart's JSON. Points are [month, rupees]; the page uses a log axis only when every value is above zero.
type InsightChart struct {
	Log     bool            `json:"log"` // every value above zero
	History [][2]any        `json:"history"`
	Path    [][2]any        `json:"path"`
	Markers []InsightMarker `json:"markers"`
}

type InsightMarker struct {
	Label   string `json:"label"`
	Target  int64  `json:"target"`
	Month   string `json:"month"`  // "" when reached or no ETA
	Months  int    `json:"months"` // from now
	Years   string `json:"years"`  // "2.5 yrs", as in the ETA table; "" when reached or no ETA
	Reached bool   `json:"reached"`
}

type InsightsPage struct {
	Ratios                   []InsightRatio
	HasHistory               bool
	NetWorth, AvgGain        int64
	MoM, YoY                 InsightChange
	YoYMonth                 string
	CAGR, CAGRNote, GainNote string
	Chart                    InsightChart
	ETAs                     []InsightETA
	PaceNote, Basis          string
	Inflation                string
	Future                   []InsightNeed
	MinMonths, IdealMonths   int64
	Form                     InsightForm
	Accounts                 []InsightAcct
	Error, EmergencyError    string
	AssumptionsOpen          bool // a failed save keeps the panel open
}

type InsightNeed struct {
	Label                           string
	Essentials, EmergencyMin, Ideal int64
}

// percent shows basis points as a percent, one decimal at most: 2300 -> "23", 2350 -> "23.5".
func percent(bp int64) string { return trim(float64(bp) / 100) }

// ppm shows parts per million as a percent: 60000 -> "6".
func ppm(v int64) string { return trim(float64(v) / 10000) }

func monthName(m string) string {
	t, _ := time.Parse("2006-01", m)
	return t.Format("Jan 2006")
}

func change(c models.Change) InsightChange {
	if !c.OK {
		return InsightChange{}
	}
	arrow := "▲"
	if c.Minor < 0 {
		arrow = "▼"
	}
	if c.Minor == 0 {
		return InsightChange{Has: true, Zero: true, Text: inrShort(0), Title: inr(0)}
	}
	out := InsightChange{Has: true, Down: c.Minor < 0, Title: inr(c.Minor), Text: arrow + " " + inrShort(abs(c.Minor))}
	if c.BP != 0 {
		out.Text += " (" + percent(abs(c.BP)) + "%)"
	}
	return out
}

// NewInsights turns the service's figures into what the page shows (D-130). The caller adds the form and picker.
func NewInsights(in models.Insights, a models.Assumptions) InsightsPage {
	pg := InsightsPage{MinMonths: a.EmergencyMonthsMin, IdealMonths: a.EmergencyMonthsIdeal, Inflation: ppm(a.InflationPPM)}
	months := func(tenths int64) string { return trim(float64(tenths)/10) + " mo" }
	add := func(id, label, tip string, r models.Ratio, value, target string, note ...InsightPart) {
		c := InsightRatio{ID: id, Label: label, Tip: tip, Value: "—", Note: note}
		switch {
		case r.Empty:
			c.Status, c.Text = "empty", strings.ToUpper(r.Reason[:1])+r.Reason[1:]
			if r.Reason == "pick accounts" {
				c.Text, c.PickLink = "Pick emergency accounts", true
			}
		case r.OK:
			c.Value, c.Status, c.Text = value, "ok", "✓ OK · target "+target
		default:
			c.Value, c.Status, c.Text = value, "short", "! Short · target "+target
			if strings.HasPrefix(target, "≤") { // an "at most" target is missed by going over
				c.Text = "! Above target · target " + target
			}
		}
		pg.Ratios = append(pg.Ratios, c)
	}
	er, ei, sr, dr := in.EmergencyCover, in.EMIIncome, in.SavingsRate, in.DebtAssets
	add("emergency", "Emergency cover", fmt.Sprintf("How many months your emergency money lasts if income stops.\nLatest balance of the accounts you picked ÷ monthly essentials.\nEssentials: your commitments as a monthly amount (rent, bills, EMIs, subscriptions); SIPs left out.\nTarget: at least %d months, ideally %d. Pick the accounts under Assumptions.", a.EmergencyMonthsMin, a.EmergencyMonthsIdeal), er, months(er.Value), fmt.Sprintf("%d mo (ideal %d)", a.EmergencyMonthsMin, a.EmergencyMonthsIdeal),
		amt(er.Part), txt(fmt.Sprintf(" in %d picked accounts ÷ ", er.Count)), amt(er.Whole), txt(" essentials"))
	add("emi", "EMI ÷ income", "Share of income that goes to loan EMIs.\nEMIs of loans still outstanding ÷ average monthly income of the last 3 check-ins.\nTarget: "+percent(a.EMIIncomeMaxBP)+"% or less.", ei, percent(ei.Value)+"%", "≤ "+percent(a.EMIIncomeMaxBP)+"%", amt(ei.Part), txt(" EMI ÷ "), amt(ei.Whole), txt(" avg income"))
	add("savings", "Savings rate", "Share of income you keep.\nSaved ÷ income over the last 3 check-ins, counted the same way as the Dashboard savings rate.\nTarget: "+percent(a.SavingsRateMinBP)+"% or more.", sr, percent(sr.Value)+"%", "≥ "+percent(a.SavingsRateMinBP)+"%", txt("last 3 months"))
	add("debt", "Debt ÷ assets", "How much of what you own is owed.\nLatest liabilities (loans, card dues) ÷ latest assets.\nTarget: "+percent(a.DebtAssetsMaxBP)+"% or less.", dr, percent(dr.Value)+"%", "≤ "+percent(a.DebtAssetsMaxBP)+"%", amt(dr.Part), txt(" ÷ "), amt(dr.Whole))
	if !er.Empty {
		c := &pg.Ratios[0]
		c.Value, c.Note = trim(float64(er.Value)/10)+" months", nil
		switch {
		case er.Ideal:
			c.Text = fmt.Sprintf("✓ Ideal %d months reached", a.EmergencyMonthsIdeal)
		case er.OK:
			c.Text = fmt.Sprintf("✓ Meets the %d-month minimum", a.EmergencyMonthsMin)
		default:
			c.Text = fmt.Sprintf("! Short of the %d-month minimum", a.EmergencyMonthsMin)
		}
		for _, m := range []int64{a.EmergencyMonthsMin, a.EmergencyMonthsIdeal} {
			need := er.Whole * m
			c.Targets = append(c.Targets, InsightTarget{strconv.FormatInt(m, 10) + " mo", need, max(need-er.Part, 0)})
		}
	}

	for _, f := range in.Future {
		label := "In " + strconv.Itoa(f.Years) + " yrs"
		if f.Years == 0 {
			label = "Today"
		}
		pg.Future = append(pg.Future, InsightNeed{label, f.Essentials, f.EmergencyMin, f.EmergencyIdeal})
	}

	h := in.Projection.History
	if len(h) == 0 {
		return pg
	}
	pg.HasHistory = true
	last, g := h[len(h)-1], in.Growth
	pg.NetWorth, pg.MoM, pg.YoY, pg.AvgGain = last.Minor, change(g.MoM), change(g.YoY), g.AvgMonthlyGain
	pg.YoYMonth = mustMonth(last.Month).AddDate(-1, 0, 0).Format("Jan 2006")
	pg.CAGR, pg.CAGRNote = "—", "needs two months of history starting above zero"
	if g.HasCAGR {
		pg.CAGR, pg.CAGRNote = percent(int64(math.Round(g.CAGR*10000)))+"%", "since "+monthName(h[0].Month)
	} else if len(h) < 13 {
		pg.CAGRNote = "needs 12 months of check-ins"
	}
	pg.GainNote = "last 12 months"
	if len(h) < 13 {
		pg.GainNote = "since the first check-in"
	}

	pr := in.Projection
	pg.Basis = "at " + percent(int64(math.Round(g.CAGR*10000))) + "% a year (CAGR)"
	if pr.Basis == models.BasisSavings {
		pg.Basis = "at " + ppm(a.ExpectedReturnPPM) + "% return + " + inrShort(in.AvgSaved) + " saved a month"
	}
	pg.Chart.Log = true
	for _, p := range append(append([]models.Point{}, pr.History...), pr.Path...) {
		if p.Minor <= 0 {
			pg.Chart.Log = false
		}
	}
	if len(pr.Path) > 0 {
		pg.PaceNote = "Solid: actual. Dashed: " + pg.Basis + ", compounded monthly."
		if pg.Chart.Log {
			pg.PaceNote += " Log scale, so each crore step stays readable."
		}
	}
	for _, p := range pr.History {
		pg.Chart.History = append(pg.Chart.History, [2]any{p.Month, p.Minor / 100})
	}
	for _, p := range pr.Path {
		pg.Chart.Path = append(pg.Chart.Path, [2]any{p.Month, p.Minor / 100})
	}
	for _, m := range pr.Markers {
		label := "₹" + strconv.FormatInt(m.Target/crore, 10) + " Cr"
		eta := InsightETA{Label: label, Reached: m.Reached, NoETA: !m.Reached && m.Month == ""}
		if m.Month != "" {
			eta.Text, eta.Years = monthName(m.Month), strconv.FormatFloat(float64(m.Months)/12, 'f', 1, 64)+" yrs"
		}
		pg.Chart.Markers = append(pg.Chart.Markers, InsightMarker{Label: label, Target: m.Target / 100, Month: m.Month, Months: m.Months, Years: eta.Years, Reached: m.Reached})
		pg.ETAs = append(pg.ETAs, eta)
	}
	return pg
}

const crore = 1_00_00_000 * 100

func mustMonth(m string) time.Time { t, _ := time.Parse("2006-01", m); return t }

// FormFor is the assumptions as the form shows them.
func FormFor(a models.Assumptions) InsightForm {
	return InsightForm{MinMonths: strconv.FormatInt(a.EmergencyMonthsMin, 10), IdealMonths: strconv.FormatInt(a.EmergencyMonthsIdeal, 10),
		EMIMax: percent(a.EMIIncomeMaxBP), SavingsMin: percent(a.SavingsRateMinBP), DebtMax: percent(a.DebtAssetsMaxBP), Inflation: ppm(a.InflationPPM), Return: ppm(a.ExpectedReturnPPM)}
}
