package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/record"
)

// T-104.1, T-104.2: every kind added in D-151 opens an account and resolves to its asset class;
// only the ones whose class depends on what they hold can be set by the user.
func TestPackKinds_T104_01_ClassAndOverride(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	for kind, want := range map[string]string{
		"ssy": "debt", "scss": "debt", "post_office_td": "debt", "post_office_rd": "debt", "post_office_mis": "debt", "nsc": "debt", "kvp": "debt",
		"rbi_bond": "debt", "govt_bond": "debt", "corporate_bond": "debt", "sgb": "gold",
		"etf": "unclassified", "reit_invit": "unclassified", "sif": "unclassified", "pms": "unclassified", "aif": "unclassified"} {
		in := ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "My " + kind, Kind: kind}
		if kind == "etf" || kind == "reit_invit" {
			if _, err := m.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
				t.Errorf("%s without a brokerage: %v", kind, err)
			}
			in.ParentID = m.acc["zerodha"]
		}
		a := m.add(t, in)
		if a.Class != "investment" || a.Nature != "asset" {
			t.Errorf("%s = %s %s", kind, a.Nature, a.Class)
		}
		if got, err := m.svc.Default(ctx, a); err != nil || got != want {
			t.Errorf("%s class = %q, %v, want %q", kind, got, err, want)
		}
		err := m.svc.SetClass(ctx, a.ID, "equity")
		if want == "unclassified" && err != nil || want != "unclassified" && !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s set class: %v", kind, err)
		}
	}
}

// T-104.3: ETFs, REITs and SGBs keep buy and sell records; deposits keep none.
func TestPackKinds_T104_03_Records(t *testing.T) {
	for kind, want := range map[string]int{"etf": 2, "reit_invit": 2, "sgb": 2, "ssy": 0, "post_office_td": 0} {
		if got := record.Types(kind, "investment"); len(got) != want {
			t.Errorf("%s records = %v, want %d types", kind, got, want)
		}
	}
}
