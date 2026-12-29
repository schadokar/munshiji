package fixtures

import (
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type mixAcct struct {
	name     string
	rupees   int64
	setClass bool
}

// mixClasses is the preview's asset mix in rupees: every class has an account and Unclassified has two (same for every scope).
var mixClasses = []struct {
	class string
	accts []mixAcct
}{
	{"equity", []mixAcct{{"Axis Bluechip Fund", 610000, false}, {"Parag Parikh Flexi Cap", 150000, false}}},
	{"intl_equity", []mixAcct{{"Nasdaq 100 FoF", 100000, false}}},
	{"debt", []mixAcct{{"PPF", 320000, false}, {"SBI FD", 50000, false}}},
	{"gold", []mixAcct{{"Sovereign gold bond", 80000, false}}},
	{"cash", []mixAcct{{"HDFC Savings", 184200, false}, {"Kotak Savings", 96500, false}}},
	{"unclassified", []mixAcct{{"Balanced Advantage Fund", 120000, true}, {"NPS", 50000, true}}},
}

// AssetMix is the Dashboard card (D-143).
func AssetMix() *view.AssetMixCard {
	var total int64
	for _, c := range mixClasses {
		for _, a := range c.accts {
			total += a.rupees
		}
	}
	card := &view.AssetMixCard{LeftOut: 1}
	for _, c := range mixClasses {
		s := view.MixSlice{Class: c.class, Name: view.ClassLabel(c.class), Colour: view.ClassColour[c.class]}
		for i, a := range c.accts {
			s.Holdings = append(s.Holdings, view.MixHolding{ID: c.class + "-" + string(rune('a'+i)), Name: a.name, Value: paise(a.rupees), SetClass: a.setClass})
			s.Total += paise(a.rupees)
		}
		s.Pct = (s.Total*100 + paise(total)/2) / paise(total)
		card.Slices = append(card.Slices, s)
		card.Donut = append(card.Donut, view.MixPoint{Name: s.Name, Value: s.Total, Colour: s.Colour, Class: c.class})
	}
	return card
}

// AssetMixChart is the Reports chart for each month from..to: the mix grows a little every month.
func AssetMixChart(from, to time.Time) *view.MixChart {
	ch := &view.MixChart{}
	for _, c := range mixClasses {
		ch.Series = append(ch.Series, view.ChartSeries{Name: view.ClassLabel(c.class), Colour: view.ClassColour[c.class]})
	}
	n := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	for i, m := 0, from; !m.After(to) && i < 24; i, m = i+1, m.AddDate(0, 1, 0) {
		ch.Labels = append(ch.Labels, m.Format("Jan 06"))
		for j, c := range mixClasses {
			var t int64
			for _, a := range c.accts {
				t += paise(a.rupees)
			}
			ch.Series[j].Data = append(ch.Series[j].Data, t*int64(90+10*i/max(n, 1))/100/100*100)
		}
	}
	return ch
}
