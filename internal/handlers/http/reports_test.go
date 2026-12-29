package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/schadokar/munshiji/internal/models"
)

func TestReports_Summary(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/reports")
	if d.Find(`a.tab.on`).Text() != "Monthly summary" {
		t.Fatal("summary is not the default tab")
	}
	// the default range is the last six months up to the latest check-in: Sep 2026 .. Feb 2027, newest first
	rows := d.Find(`[data-testid=sum-row]`)
	if rows.Length() != 6 || !strings.HasPrefix(strings.TrimSpace(rows.First().Find("td").First().Text()), "Feb 2027") {
		t.Fatalf("rows = %d, first = %q", rows.Length(), rows.First().Find("td").First().Text())
	}
	col := func(row *goquery.Selection, name string) string {
		return strings.TrimSpace(row.Find(`[data-col=` + name + `]`).First().Text())
	}
	// each column has an (i) with its formula; no Expenses/Bills columns (T-90.8)
	head := d.Find(`[data-testid=sum-head]`)
	if n := head.Find(`button.info`).Length(); n != 4 {
		t.Errorf("info buttons = %d, want 4", n)
	}
	for _, id := range []string{"rep-in", "rep-out", "rep-invested", "rep-cash"} {
		if tip := head.Find(`#tip-` + id).Text(); !strings.Contains(tip, "=") {
			t.Errorf("%s tip = %q", id, tip)
		}
	}
	if head.Find(`#tip-rep-expenses, #tip-rep-bills`).Length() != 0 {
		t.Error("Expenses/Bills columns still shown")
	}
	feb := rows.First() // T-90.8 with a card owed: money in 1,50,000, out 50,000 (EMI 30,000 / other 20,000), invested 10,000, cash left 90,000
	for col_, want := range map[string]string{"money-in": "₹1,50,000", "money-out": "₹50,000 · 33%EMI ₹30,000 / Other ₹20,000",
		"invested": "₹10,000 · 7%", "cash": "₹90,000 · 60%₹25,000 owed on card"} {
		if got := col(feb, col_); got != want {
			t.Errorf("Feb %s = %q, want %q", col_, got, want)
		}
	}
	if d.Find(`[data-col=interest], [data-col=principal], [data-col=exp-pct], [data-col=bills]`).Length() != 0 {
		t.Error("old columns still shown")
	}
	// Priya never checked in: marked in every month, never shown as zero; before January both are missing
	if !strings.Contains(feb.Find(".missing").Text(), "no check-in: Priya") {
		t.Errorf("Feb missing = %q", feb.Find(".missing").Text())
	}
	oct := rows.Eq(4)
	if !strings.Contains(oct.Text(), "no check-in: Shubham, Priya") || col(oct, "money-in") != "—" {
		t.Errorf("Oct = %q", oct.Text())
	}
	// January is a baseline (T-91.7): badged, no flows, not counted
	if jan := rows.Eq(1); col(jan, "money-in") != "—" || !strings.Contains(jan.Find(".missing").Text(), "baseline") {
		t.Errorf("Jan = %q", jan.Text())
	}
	total := d.Find(`[data-testid=sum-total]`)
	if !strings.Contains(total.Text(), "1 month") || strings.Contains(total.Text(), "2 months") || !strings.HasPrefix(col(total, "money-out"), "₹50,000") || col(total, "money-in") != "₹1,50,000" {
		t.Errorf("total = %q", total.Text())
	}
	// the chart has the months with data
	if data := d.Find(`#bars-data`).Text(); !strings.Contains(data, `"labels":["Feb"]`) || !strings.Contains(data, `"name":"Money out"`) || !strings.Contains(data, `"name":"Cash left"`) || strings.Contains(data, "Bills") {
		t.Errorf("chart data = %s", data)
	}
	// a range form
	d, _ = e.page("/reports?tab=summary&from=2027-02&to=2027-02")
	if d.Find(`[data-testid=sum-row]`).Length() != 1 || d.Find(`input[name=from]`).AttrOr("value", "") != "2027-02" {
		t.Error("range not applied")
	}
	for _, bad := range []string{"/reports?from=2027-03&to=2027-01", "/reports?from=2020-01&to=2027-01"} {
		if resp, _ := e.get(bad); resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("GET %s = %d", bad, resp.StatusCode)
		}
	}
	// Priya's Scope: no data at all, all months marked
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/reports")
	if d.Find(`[data-testid=sum-total]`).Length() != 0 { // T-91.9: no counted month, no total row
		t.Errorf("Priya total = %q", d.Find(`[data-testid=sum-total]`).Text())
	}
}

// T-91.7: on a one-profile Scope the baseline month has the bare badge and "—" cells, and the total counts only Feb.
func TestReports_T91_07_BaselineMonth(t *testing.T) {
	e := newSeeded(t)
	e.get("/scope?to=" + string(e.sir.ID))
	d, _ := e.page("/reports")
	jan := d.Find(`[data-testid=sum-row]`).Eq(1)
	if got := jan.Find(".missing").Text(); got != "baseline" {
		t.Errorf("badge = %q", got)
	}
	for _, col := range []string{"money-in", "money-out", "invested", "cash"} {
		if got := strings.TrimSpace(jan.Find(`[data-col=` + col + `]`).Text()); got != "—" {
			t.Errorf("Jan %s = %q", col, got)
		}
	}
	if got := text(d, `[data-testid=sum-total] td`); got != "1 month" {
		t.Errorf("total label = %q", got)
	}
	if data := d.Find(`#bars-data`).Text(); !strings.Contains(data, `"labels":["Feb"]`) {
		t.Errorf("chart = %s", data)
	}
}

// T-91.8: Priya's first check-in (Feb) is a baseline, Sir's has flows: Feb counts and names her. Jan (Sir baseline, Priya absent) does not count.
func TestReports_T91_08_MixedMonth(t *testing.T) {
	e := newSeeded(t)
	if _, err := e.deps.Checkins.Create(t.Context(), models.Checkin{ProfileID: e.priya.ID, CheckedOn: "2027-02-28",
		Balances: []models.CheckinBalance{{AccountID: e.acc["SBI Savings"], Amount: rupees(300000)}}}); err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/reports")
	rows := d.Find(`[data-testid=sum-row]`)
	feb := rows.First()
	if got := feb.Find(".missing").Text(); got != "baseline: Priya" {
		t.Errorf("Feb badge = %q", got)
	}
	if got := strings.TrimSpace(feb.Find(`[data-col=money-in]`).Text()); got != "₹1,50,000" {
		t.Errorf("Feb money in = %q", got)
	}
	if got := text(d, `[data-testid=sum-total] td`); got != "1 month" {
		t.Errorf("total label = %q", got)
	}
	if got := strings.TrimSpace(rows.Eq(5).Find(`[data-col=money-in]`).Text()); got != "—" || !strings.Contains(rows.Eq(5).Text(), "no check-in: Shubham, Priya") {
		t.Errorf("Sep = %q", rows.Eq(5).Text())
	}
}

// T-91.9: a range holding only the baseline month shows the badged row, no total row and an empty chart.
func TestReports_T91_09_OnlyBaseline(t *testing.T) {
	e := newSeeded(t)
	e.get("/scope?to=" + string(e.sir.ID))
	d, _ := e.page("/reports?tab=summary&from=2027-01&to=2027-01")
	if d.Find(`[data-testid=sum-row]`).Length() != 1 || d.Find(`[data-testid=sum-row] .missing`).Text() != "baseline" {
		t.Errorf("rows = %q", d.Find(`[data-testid=sum-row]`).Text())
	}
	if d.Find(`[data-testid=sum-total]`).Length() != 0 {
		t.Error("total row shown")
	}
	if data := d.Find(`#bars-data`).Text(); strings.Contains(data, `"labels":["`) {
		t.Errorf("chart = %s", data)
	}
}

func TestReports_Timeline(t *testing.T) {
	e := newSeeded(t)
	hdfc := string(e.acc["HDFC Salary"])
	d, _ := e.page("/reports?tab=timeline&account=" + hdfc)
	rows := d.Find(`[data-testid=tl-row]`)
	if rows.Length() != 2 {
		t.Fatalf("rows = %d", rows.Length())
	}
	feb, jan := rows.First().Text(), rows.Last().Text()
	for _, want := range []string{"28 Feb 2027", "₹2,90,000", "▲ ₹90,000", "₹12,000"} {
		if !strings.Contains(feb, want) {
			t.Errorf("Feb row %q lacks %q", feb, want)
		}
	}
	if !strings.Contains(jan, "baseline") {
		t.Errorf("Jan row %q", jan)
	}
	if d.Find(`#line-data`).Length() != 1 || !strings.Contains(text(d, `[data-testid=tl-info]`), "2 check-ins") {
		t.Error("chart or info missing")
	}
	// the picker lists the Scope's accounts, grouped
	if d.Find(`select[name=account] optgroup`).Length() < 4 || d.Find(`select[name=account] option[selected]`).AttrOr("value", "") != hdfc {
		t.Error("picker or selection wrong")
	}
	// a liability: the card falling is good; charged expenses show
	d, _ = e.page("/reports?tab=timeline&account=" + string(e.acc["ICICI Card"]))
	if !strings.Contains(d.Find(`[data-testid=tl-head]`).Text(), "Outstanding") || !strings.Contains(d.Find(`[data-testid=tl-row]`).First().Text(), "₹5,000") {
		t.Errorf("card rows = %q", d.Find(`[data-testid=tl-row]`).First().Text())
	}
	if d.Find(`[data-testid=tl-row]`).First().Find(".bad").Length() != 1 { // owing more is bad
		t.Error("a rising liability is not marked bad")
	}
	// a loan: the same figures as the Loans page
	d, _ = e.page("/reports?tab=timeline&account=" + string(e.acc["Home loan"]))
	loan := d.Find(`[data-testid=tl-row]`).First().Text()
	for _, want := range []string{"₹30,000", "₹25,000", "₹5,000", "₹29,95,000", "8.50%"} {
		if !strings.Contains(loan, want) {
			t.Errorf("loan row %q lacks %q", loan, want)
		}
	}
	if d.Find(`[data-testid=tl-row]`).First().Find(".good").Length() != 1 {
		t.Error("a falling loan is not marked good")
	}
	// no account chosen: the first one; an account with no check-in says so
	if d, _ = e.page("/reports?tab=timeline"); d.Find(`[data-testid=tl-row]`).Length() == 0 && d.Find(`[data-testid=no-checkins]`).Length() == 0 {
		t.Error("nothing selected by default")
	}
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/reports?tab=timeline&account=" + hdfc)
	if !strings.Contains(text(d, `[data-testid=account-missing]`), "isn't in this Scope") {
		t.Errorf("out of scope = %q", text(d, `[data-testid=account-missing]`))
	}
	d, _ = e.page("/reports?tab=timeline&account=nope")
	if !strings.Contains(text(d, `[data-testid=account-missing]`), "Unknown account") {
		t.Errorf("unknown = %q", text(d, `[data-testid=account-missing]`))
	}
	d, _ = e.page("/reports?tab=timeline&account=" + string(e.acc["SBI Savings"]))
	if d.Find(`[data-testid=no-checkins]`).Length() != 1 {
		t.Error("an account with no check-in has no empty state")
	}
}

// A brokerage account only holds idle cash (D-065), so it has no timeline; its holdings still do.
func TestReports_TimelineSkipsBrokerage(t *testing.T) {
	e := newSeeded(t)
	zerodha, ppfas := string(e.acc["Zerodha Coin"]), string(e.acc["PPFAS Flexi Cap"])
	d, _ := e.page("/reports?tab=timeline")
	if d.Find(`select[name=account] option[value="`+zerodha+`"]`).Length() != 0 {
		t.Error("brokerage account is in the picker")
	}
	if d.Find(`select[name=account] option[value="`+ppfas+`"]`).Length() != 1 {
		t.Error("a brokerage's holding is missing from the picker")
	}
	d, _ = e.page("/reports?tab=timeline&account=" + zerodha)
	if !strings.Contains(text(d, `[data-testid=account-missing]`), "idle cash") {
		t.Errorf("direct link = %q", text(d, `[data-testid=account-missing]`))
	}
	if d, _ = e.page("/accounts/" + zerodha + "/edit"); d.Find(`[data-testid=history]`).Length() != 0 {
		t.Error("the brokerage drawer links to a timeline that does not exist")
	}
	if d, _ = e.page("/accounts/" + ppfas + "/edit"); d.Find(`[data-testid=history]`).Length() != 1 {
		t.Error("a holding lost its history link")
	}
}
