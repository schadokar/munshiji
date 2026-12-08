package fixtures

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ExportCSV is the stand-in for the exporter (D-019): transactions and investment flows of the
// check-ins in a month range, for one active profile or "all".
func ExportCSV(profile string, from, to time.Time) (transactions, flows string) {
	money := func(p int64) string { return fmt.Sprintf("%d.%02d", p/100, p%100) }
	inScope := func(name string) (string, bool) {
		p, ok := ProfileBySlug(strings.ToLower(name))
		return p.Name, ok && (profile == "all" || profile == p.Slug())
	}
	inRange := func(t time.Time) bool { return monthKey(t) >= monthKey(from) && monthKey(t) <= monthKey(to) }

	var tx, fl bytes.Buffer
	tw, fw := csv.NewWriter(&tx), csv.NewWriter(&fl)
	tw.Write([]string{"date", "profile", "kind", "category", "account", "note", "amount"})
	fw.Write([]string{"date", "profile", "account", "kind", "amount"})

	list := append([]checkin(nil), checkins...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].date.Before(list[j].date) })
	for _, c := range list {
		name, ok := inScope(c.profile)
		if !ok || !inRange(c.date) {
			continue
		}
		day := c.date.Format("2006-01-02")
		for _, e := range c.exp {
			tw.Write([]string{day, name, "expense", e.cat, e.account, e.note, money(e.paise)})
		}
		for _, w := range c.wd {
			tw.Write([]string{day, name, "withdrawal", "", w.from + " → " + w.to, w.note, money(w.paise)})
		}
	}
	for _, c := range ciDefs {
		name, ok := inScope(c.name)
		if !ok || !inRange(c.date) {
			continue
		}
		accts := map[string]string{}
		for _, a := range c.accts {
			accts[a.id] = a.name
		}
		for _, l := range c.contribs {
			fw.Write([]string{c.date.Format("2006-01-02"), name, accts[l.acc], "contribution", money(paise(l.val))})
		}
	}
	tw.Flush()
	fw.Flush()
	return tx.String(), fl.String()
}
