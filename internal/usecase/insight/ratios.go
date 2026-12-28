package insight

import (
	"context"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/commitment"
	"github.com/schadokar/munshiji/internal/usecase/loan"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

// Ports: what Insights reads, each implemented by an existing usecase.
type Commitments interface {
	List(ctx context.Context, scope models.Scope, typ string) ([]models.Commitment, error)
}

type Ledger interface {
	ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error)
}

type Loans interface {
	ListLoans(ctx context.Context, scope models.Scope) ([]loan.ListRow, error)
	GetLoan(ctx context.Context, id models.ID) (loan.Detail, error)
}

type Report interface {
	MonthlySummary(ctx context.Context, scope models.Scope, fromMonth, toMonth string) (report.Summary, error)
	NetWorthSeries(ctx context.Context, scope models.Scope, endMonth string, months int) ([]report.NetWorthPoint, error)
	AccountValues(ctx context.Context, scope models.Scope) (report.AccountValues, error)
}

type Packs interface{ Pack() models.Pack }

const (
	incomeMonths = 3   // check-in months averaged for income and savings rate
	lookback     = 12  // months searched for those check-in months
	seriesMonths = 240 // the longest net worth series report allows
)

// ratio is part/whole in basis points (scale 10000) or tenths (scale 10), rounded half up; Empty with reason when whole is not above zero.
func ratio(part, whole, scale int64, reason string) models.Ratio {
	if whole <= 0 {
		return models.Ratio{Empty: true, Reason: reason, Part: part, Whole: whole}
	}
	return models.Ratio{Value: roundDiv(part*scale, whole), Part: part, Whole: whole}
}

// roundDiv is a/b (b > 0) rounded half away from zero.
func roundDiv(a, b int64) int64 {
	if a < 0 {
		return -roundDiv(-a, b)
	}
	return (2*a + b) / (2 * b)
}

// atMost / atLeast set OK against target (basis points).
func atMost(r models.Ratio, target int64) models.Ratio {
	r.Target, r.OK = target, !r.Empty && r.Value <= target
	return r
}

func atLeast(r models.Ratio, target int64) models.Ratio {
	r.Target, r.OK = target, !r.Empty && r.Value >= target
	return r
}

// Insights computes the Scope's ratios and growth (D-130).
func (s *Service) Insights(ctx context.Context, scope models.Scope) (models.Insights, error) {
	var in models.Insights
	a, err := s.store.Assumptions(ctx)
	if err != nil {
		return in, err
	}
	vals, err := s.report.AccountValues(ctx, scope)
	if err != nil {
		return in, err
	}
	toBase, err := s.converter(ctx, scope, vals)
	if err != nil {
		return in, err
	}
	if in.Essentials, err = s.essentials(ctx, scope, toBase); err != nil {
		return in, err
	}
	moneyIn, saved, avg, avgSaved, err := s.income(ctx, scope)
	if err != nil {
		return in, err
	}
	in.AvgIncome, in.AvgSaved = avg, avgSaved
	for _, y := range []int{0, 5, 10, 20} {
		e := Inflate(in.Essentials, a.InflationPPM, y)
		in.Future = append(in.Future, models.FutureNeed{Years: y, Essentials: e, EmergencyMin: e * a.EmergencyMonthsMin, EmergencyIdeal: e * a.EmergencyMonthsIdeal})
	}

	picks, err := s.store.EmergencyAccounts(ctx, scope)
	if err != nil {
		return in, err
	}
	var cash int64
	for _, id := range picks {
		cash += vals.ByAccount[id].Value
	}
	if len(picks) == 0 {
		in.EmergencyCover = models.Ratio{Empty: true, Reason: "pick accounts", Target: a.EmergencyMonthsMin * 10}
	} else {
		in.EmergencyCover = atLeast(ratio(cash, in.Essentials, 10, "no commitments"), a.EmergencyMonthsMin*10)
		in.EmergencyCover.Ideal = in.EmergencyCover.OK && in.EmergencyCover.Value >= a.EmergencyMonthsIdeal*10
		in.EmergencyCover.Count = len(picks)
	}

	emi, err := s.emis(ctx, scope, toBase)
	if err != nil {
		return in, err
	}
	in.EMIIncome = atMost(ratio(emi, avg, 10000, "no income"), a.EMIIncomeMaxBP)
	in.SavingsRate = atLeast(ratio(saved, moneyIn, 10000, "no income"), a.SavingsRateMinBP)

	var end string // the series ends at the latest check-in month, as the Dashboard does
	for _, d := range vals.AsOf {
		end = max(end, d[:7])
	}
	if end == "" {
		in.DebtAssets = models.Ratio{Empty: true, Reason: "no check-ins"}
		return in, nil
	}
	pts, err := s.report.NetWorthSeries(ctx, scope, end, seriesMonths)
	if err != nil {
		return in, err
	}
	for len(pts) > 0 && pts[0].Assets == 0 && pts[0].Liabilities == 0 { // months before the first check-in
		pts = pts[1:]
	}
	if len(pts) == 0 {
		in.DebtAssets = models.Ratio{Empty: true, Reason: "no check-ins"}
		return in, nil
	}
	last := pts[len(pts)-1]
	in.DebtAssets = atMost(ratio(last.Liabilities, last.Assets, 10000, "no assets"), a.DebtAssetsMaxBP)
	in.Growth = growth(pts)
	in.Projection = project(pts, in.Growth, avgSaved, a.ExpectedReturnPPM)
	return in, nil
}

// converter turns an amount of an account's currency into base currency at the account's latest check-in rate
// (as the Commitments page does); no account means base. false: no rate yet.
type converter func(account models.ID, amount int64) (int64, bool)

func (s *Service) converter(ctx context.Context, scope models.Scope, vals report.AccountValues) (converter, error) {
	accounts, err := s.ledger.ListAccounts(ctx, scope, true)
	if err != nil {
		return nil, err
	}
	cur := map[models.ID]models.Currency{}
	for _, a := range accounts {
		cur[a.ID] = a.Currency
	}
	base := s.packs.Pack().BaseCurrency
	return func(id models.ID, amount int64) (int64, bool) {
		c := cur[id]
		if c == "" || c == base {
			return amount, true
		}
		conv, err := (models.Money{Minor: amount, Currency: c}).Convert(base, vals.ByAccount[id].RateMicros)
		return conv.Minor, err == nil
	}, nil
}

// essentials is the monthly outflow of the Scope's commitments except SIPs, in base currency.
func (s *Service) essentials(ctx context.Context, scope models.Scope, toBase converter) (int64, error) {
	list, err := s.commitments.List(ctx, scope, "")
	if err != nil {
		return 0, err
	}
	o := commitment.Outflow(list, func(m models.Commitment) (int64, bool) { return toBase(m.AccountID, m.Amount) })
	return o.Monthly - o.ByType["sip"], nil
}

// income returns the summed income, money in (D-139) and saved (invested + cash left) of the last three check-in months, and their monthly averages.
func (s *Service) income(ctx context.Context, scope models.Scope) (moneyIn, saved, avg, avgSaved int64, err error) {
	now := s.clock.Now()
	sum, err := s.report.MonthlySummary(ctx, scope, now.AddDate(0, -(lookback-1), 0).Format("2006-01"), now.Format("2006-01"))
	if err != nil {
		return
	}
	n := 0
	var income int64
	for i := len(sum.Months) - 1; i >= 0 && n < incomeMonths; i-- {
		m := sum.Months[i]
		if m.Checkins == 0 || len(m.Baselines) == m.Checkins { // no flows to count
			continue
		}
		n++
		income += m.Income.Minor
		moneyIn += m.MoneyIn.Minor
		saved += m.Invested.Minor + m.CashLeft.Minor
	}
	if n > 0 {
		avg, avgSaved = income/int64(n), saved/int64(n)
	}
	return
}

// emis is the monthly EMI, in base currency, of the Scope's loans that still have something outstanding.
func (s *Service) emis(ctx context.Context, scope models.Scope, toBase converter) (int64, error) {
	rows, err := s.loans.ListLoans(ctx, scope)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, r := range rows {
		if !r.HasOutstanding || r.Outstanding <= 0 {
			continue
		}
		d, err := s.loans.GetLoan(ctx, r.AccountID)
		if err != nil {
			return 0, err
		}
		if e, ok := toBase(r.AccountID, d.EMI); ok { // no rate yet: left out, as Outflow does
			total += e
		}
	}
	return total, nil
}

func change(now, then report.NetWorthPoint) models.Change {
	n, t := now.Assets-now.Liabilities, then.Assets-then.Liabilities
	c := models.Change{Minor: n - t, OK: true}
	if t > 0 {
		c.BP = ratio(n-t, t, 10000, "").Value
	}
	return c
}

// growth reads the trimmed, month-by-month net worth series (oldest first, at least one point).
func growth(pts []report.NetWorthPoint) models.Growth {
	var g models.Growth
	n := len(pts)
	last := pts[n-1]
	net := func(p report.NetWorthPoint) int64 { return p.Assets - p.Liabilities }
	span := n - 1
	if n >= 2 {
		g.MoM = change(last, pts[n-2])
	}
	if n >= 13 {
		g.YoY = change(last, pts[n-13])
	}
	if span >= 12 { // a shorter history says too little (D-132)
		g.CAGR, g.HasCAGR = CAGR(net(pts[0]), net(last), span)
	}
	if span > 0 {
		m := min(span, 12)
		g.AvgMonthlyGain = roundDiv(net(last)-net(pts[n-1-m]), int64(m)*100) * 100 // nearest rupee
	}
	return g
}
