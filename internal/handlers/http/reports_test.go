package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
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
	feb := rows.First()
	for col_, want := range map[string]string{"income": "₹1,50,000", "interest": "₹25,000", "invested": "₹10,000", "principal": "₹5,000", "cash": "₹85,000"} {
		if got := col(feb, col_); got != want {
			t.Errorf("Feb %s = %q, want %q", col_, got, want)
		}
	}
	if !strings.HasPrefix(col(feb, "spent"), "₹50,000") || !strings.Contains(col(feb, "spent"), "₹17 K") && !strings.Contains(col(feb, "spent"), "₹17,000") && !strings.Contains(col(feb, "spent"), "17") {
		t.Errorf("Feb spent = %q", col(feb, "spent"))
	}
	if col(feb, "spent-pct") != "33%" || col(feb, "inv-pct") != "7%" || col(feb, "prin-pct") != "3%" {
		t.Errorf("percentages = %q %q %q", col(feb, "spent-pct"), col(feb, "inv-pct"), col(feb, "prin-pct"))
	}
	// Priya never checked in: marked in every month, never shown as zero; before January both are missing
	if !strings.Contains(feb.Find(".missing").Text(), "no check-in: Priya") {
		t.Errorf("Feb missing = %q", feb.Find(".missing").Text())
	}
	oct := rows.Eq(4)
	if !strings.Contains(oct.Text(), "no check-in: Priya, Shubham") || col(oct, "income") != "—" {
		t.Errorf("Oct = %q", oct.Text())
	}
	// January is a baseline: it counts as a month with data but has no flows
	if jan := rows.Eq(1); col(jan, "income") != "₹0" {
		t.Errorf("Jan income = %q", col(jan, "income"))
	}
	total := d.Find(`[data-testid=sum-total]`)
	if !strings.Contains(total.Text(), "2 months") || col(total, "spent") != "₹50,000" || col(total, "income") != "₹1,50,000" {
		t.Errorf("total = %q", total.Text())
	}
	// the chart has the months with data
	if data := d.Find(`#bars-data`).Text(); !strings.Contains(data, `"labels":["Jan","Feb"]`) || !strings.Contains(data, "Loan principal repaid") {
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
	if strings.Contains(d.Find(`[data-testid=sum-total]`).Text(), "2 months") || !strings.Contains(d.Find(`[data-testid=sum-total]`).Text(), "0 months") {
		t.Errorf("Priya total = %q", d.Find(`[data-testid=sum-total]`).Text())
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

func TestWithdrawal_DifferentCurrenciesNeedBothAmounts(t *testing.T) {
	e := newSeeded(t)
	ctx := t.Context()
	us := e.addAccount("US Brokerage", "brokerage", e.priya.ID, "", "USD")
	stock := e.addAccount("US Stock", "stock", e.priya.ID, "US Brokerage", "USD")
	f := url.Values{"profile": {string(e.priya.ID)}, "date": {"2027-03-31"}, "fx.USD": {"84"},
		"acc." + string(e.acc["SBI Savings"]): {"1,00,000"}, "acc." + string(us): {"100"}, "acc." + string(stock): {"1,000"},
		"wd.0.from": {string(stock)}, "wd.0.to": {string(e.acc["SBI Savings"])}, "wd.0.val": {"500"}}
	_, body := e.post("/checkins/preview", f)
	if n := doc(t, body).Find(`[data-testid=live-notice]`).Text(); !strings.Contains(n, "different currencies") {
		t.Errorf("preview notice = %q", n)
	}
	resp, body := e.post("/checkins", f)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "different currencies") {
		t.Errorf("save = %d", resp.StatusCode)
	}
	if v, _ := e.deps.Checkins.List(ctx, mustScope(e.priya.ID), "", ""); len(v) != 0 {
		t.Error("the refused check-in was saved")
	}
}
