package commitment

import (
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

func asIs(c models.Commitment) (int64, bool) { return c.Amount, true }

func TestOutflow(t *testing.T) {
	sip := models.Commitment{Name: "SIP", Amount: 800000, Payment: "fixed", Frequency: "monthly", Type: "sip", Active: true}
	bill := models.Commitment{Name: "Insurance", Amount: 1200000, Payment: "fixed", Frequency: "yearly", Type: "bills", Active: true}

	// T-59.1: monthly 8,000 + yearly 12,000 -> 9,000 a month, 1,08,000 a year
	o := Outflow([]models.Commitment{sip, bill}, asIs)
	if o.Monthly != 900000 || o.Yearly != 10800000 || o.ByType["sip"] != 800000 || o.ByType["bills"] != 100000 || o.ByType["debt"] != 0 || o.LeftOut != 0 {
		t.Errorf("T-59.1 = %+v", o)
	}

	// T-59.2: inactive and one-time change nothing
	emi := models.Commitment{Amount: 500000, Payment: "fixed", Frequency: "monthly", Type: "debt", Active: false}
	once := models.Commitment{Amount: 2000000, Payment: "one-time", Frequency: "monthly", Type: "bills", Active: true}
	if got := Outflow([]models.Commitment{sip, bill, emi, once}, asIs); got.Monthly != o.Monthly || got.Yearly != o.Yearly || got.LeftOut != 0 {
		t.Errorf("T-59.2 = %+v", got)
	}

	// T-59.3: converted amounts count, an unconvertible one is left out and counted
	usd := models.Commitment{Name: "USD", Amount: 10000, Payment: "fixed", Frequency: "monthly", Type: "subscription", Active: true}
	conv := func(c models.Commitment) (int64, bool) { return c.Amount * 84, c.Name == "USD" } // USD 100 at 84 = 8,400 (odd value: FX)
	got := Outflow([]models.Commitment{usd, sip}, conv)
	if got.ByType["subscription"] != 840000 || got.ByType["sip"] != 0 || got.LeftOut != 1 {
		t.Errorf("T-59.3 = %+v", got)
	}

	// a yearly amount that does not divide by 12 rounds to the nearest paisa (odd value: rounding)
	odd := models.Commitment{Amount: 1000, Payment: "fixed", Frequency: "yearly", Type: "bills", Active: true}
	if got := Outflow([]models.Commitment{odd}, asIs); got.Monthly != 83 || got.Yearly != 1000 {
		t.Errorf("rounding = %+v", got)
	}
}
