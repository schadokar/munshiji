package fixtures

import (
	"fmt"
	"math"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

func sumP(xs []int64) (t int64) {
	for _, x := range xs {
		t += x
	}
	return
}

// calc applies the spending formula (D-032/D-033/D-035/D-047/D-057) to one check-in.
//
//	spent = income + (cash+receivable)(open) − (cash+receivable)(close) − contributions + loan interest + withdrawals
//	untracked = spent − loan interest − expenses (D-058)
//	loan interest = EMI paid − drop in outstanding; principal repaid = EMI paid − interest
//
// A loan's baseline check-in has no interest or principal (D-043), so its contributions are ignored.
func calc(c ciDef, in Inputs) view.LivePanel {
	var p view.LivePanel
	rate := func(a ciAcct) float64 {
		if a.currency == "" {
			return 1
		}
		if r := in.Rates[a.currency]; r > 0 {
			return r
		}
		return c.fxVal[a.currency]
	}
	inINR := func(a ciAcct, v int64) int64 { return int64(math.Round(float64(v) * rate(a))) }
	now := func(a ciAcct) int64 {
		if v, ok := in.Balances[a.id]; ok {
			return inINR(a, v)
		}
		return inINR(a, paise(a.val))
	}
	before := func(a ciAcct) int64 { return inINR(a, paise(a.prev)) }

	var open, closing int64
	byID := map[string]ciAcct{}
	var assetsPrev, liabPrev int64
	for _, a := range c.accts {
		byID[a.id] = a
		if a.currency != "" && rate(a) == 0 {
			p.Notices = append(p.Notices, "Enter the "+a.currency+" rate in section 6.")
		}
		sign := int64(1)
		if a.side == "liab" {
			sign = -1
			p.Liabilities += now(a)
			liabPrev += before(a)
		} else {
			p.Assets += now(a)
			assetsPrev += before(a)
		}
		if isCashLike(a) {
			open += sign * before(a)
			closing += sign * now(a)
		}
	}
	p.NetWorth = p.Assets - p.Liabilities
	p.NWChange = p.NetWorth - (assetsPrev - liabPrev)
	p.Since = "since " + c.prevDate.Format("2 Jan")

	if in.Posted {
		p.Income, p.Tracked, p.Withdrawals = sumP(in.Income), sumP(in.Expenses), sumP(in.Withdrawals)
	} else {
		for _, l := range c.income {
			p.Income += paise(l.val)
		}
		for _, e := range c.expenses {
			p.Tracked += paise(e.val)
		}
		for _, w := range c.withdrawals {
			p.Withdrawals += paise(w.val)
		}
	}
	var loanPaid int64
	for _, l := range c.contribs {
		a := byID[l.acc]
		if a.baseline {
			continue
		}
		v, ok := in.Contribs[l.acc]
		if !ok {
			v = paise(l.val)
		}
		p.Contributions += v
		switch a.class {
		case "investment":
			p.Invested += v
		case "loan":
			loanPaid += v
			p.LoanInterest += v - (before(a) - now(a))
		}
	}
	p.Principal = loanPaid - p.LoanInterest
	p.ToCash = closing - open
	p.Spent = p.Income + open - closing - p.Contributions + p.LoanInterest + p.Withdrawals
	p.Untracked = p.Spent - p.LoanInterest - p.Tracked // D-058: interest is known, not untracked
	p.Identity = p.Income+p.Withdrawals == p.Spent+p.Invested+p.Principal+p.ToCash
	p.Warning = p.Spent < 0 || p.Untracked < 0

	share := func(n int64) string {
		if p.Income <= 0 {
			return "–"
		}
		return fmt.Sprintf("%d%%", int(math.Round(float64(n)*100/float64(p.Income))))
	}
	p.InvestedPct, p.PrincipalPct, p.ToCashPct = share(p.Invested), share(p.Principal), share(p.ToCash)
	p.UntrackedPct = "0%"
	if base := p.Spent - p.LoanInterest; base != 0 {
		p.UntrackedPct = fmt.Sprintf("%d%%", int(math.Round(float64(p.Untracked)*100/float64(base))))
	}
	if in.Invalid > 0 {
		p.Notices = append(p.Notices, fmt.Sprintf("%d field(s) are not valid numbers and are ignored here.", in.Invalid))
	}
	return p
}
