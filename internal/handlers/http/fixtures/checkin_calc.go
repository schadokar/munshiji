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

// calc applies the cash-flow model (D-139) to one check-in.
//
//	money in = income + withdrawals + money lent repaid
//	cash left = cash(close) − cash(open); cash = bank, cash in hand, wallets
//	money out = money in − invested − cash left
//
// A loan's baseline check-in has no EMI (D-043), so its contributions are ignored.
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

	var open, closing, lentRepaid int64
	byID := map[string]ciAcct{}
	var assetsPrev, liabPrev int64
	for _, a := range c.accts {
		byID[a.id] = a
		if a.currency != "" && rate(a) == 0 {
			p.Notices = append(p.Notices, "Enter the "+a.currency+" rate in section 6.")
		}
		if a.side == "liab" {
			p.Liabilities += now(a)
			if a.class == "cash" {
				p.CardOwed += now(a)
			}
			liabPrev += before(a)
		} else {
			p.Assets += now(a)
			assetsPrev += before(a)
		}
		if isCashAsset(a) {
			open += before(a)
			closing += now(a)
		}
		if a.class == "receivable" && before(a) > now(a) {
			lentRepaid += before(a) - now(a)
		}
	}
	p.NetWorth = p.Assets - p.Liabilities
	p.NWChange = p.NetWorth - (assetsPrev - liabPrev)
	p.Since = "since " + c.prevDate.Format("2 Jan")

	var withdrawals int64
	if in.Posted {
		p.Income, p.Tracked, withdrawals = sumP(in.Income), sumP(in.Expenses), sumP(in.Withdrawals)
	} else {
		for _, l := range c.income {
			p.Income += paise(l.val)
		}
		for _, e := range c.expenses {
			p.Tracked += paise(e.val)
		}
		for _, w := range c.withdrawals {
			withdrawals += paise(w.val)
		}
	}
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
			p.EMI += v
		}
	}
	p.MoneyIn = p.Income + withdrawals + lentRepaid
	p.CashLeft = closing - open
	p.MoneyOut = p.MoneyIn - p.Invested - p.CashLeft
	p.Identity = p.MoneyIn == p.MoneyOut+p.Invested+p.CashLeft

	share := func(n int64) string {
		if p.MoneyIn <= 0 {
			return "–"
		}
		return fmt.Sprintf("%d%%", int(math.Round(float64(n)*100/float64(p.MoneyIn))))
	}
	p.MoneyOutPct, p.InvestedPct, p.CashLeftPct = share(p.MoneyOut), share(p.Invested), share(p.CashLeft)
	if in.Invalid > 0 {
		p.Notices = append(p.Notices, fmt.Sprintf("%d field(s) are not valid numbers and are ignored here.", in.Invalid))
	}
	return p
}
