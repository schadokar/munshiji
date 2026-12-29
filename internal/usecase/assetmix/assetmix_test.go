package assetmix

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

type fakeAccounts struct{ a models.Account }

func (f fakeAccounts) GetAccount(context.Context, models.ID) (models.Account, error) { return f.a, nil }
func (f fakeAccounts) ListAccounts(context.Context, models.Scope, bool) ([]models.AccountRow, error) {
	return []models.AccountRow{{Account: f.a}}, nil
}

type fakeStore struct{ set int }

func (f *fakeStore) ListAssetMix(context.Context, models.Scope) (map[models.ID][]models.AssetShare, error) {
	return nil, nil
}
func (f *fakeStore) SetAssetMix(context.Context, models.ID, []models.AssetShare) error {
	f.set++
	return nil
}

type fakeCheckins struct{ v checkin.View }

func (f fakeCheckins) List(context.Context, models.Scope, string, string) ([]checkin.View, error) {
	return []checkin.View{f.v}, nil
}

type fakePacks struct{}

func (fakePacks) Pack() models.Pack {
	return models.Pack{BaseCurrency: "INR", Kinds: []models.Kind{{ID: "savings", AssetClass: "cash"}}}
}

func (f fakePacks) Kind(id string) (models.Kind, error) {
	for _, k := range f.Pack().Kinds {
		if k.ID == id {
			return k, nil
		}
	}
	return models.Kind{}, models.ErrNotFound
}

// T-96.7: a foreign account whose check-in has no rate is left out and counted.
func TestDistribution_T96_07_NoRate(t *testing.T) {
	a := models.Account{ID: "a", ProfileID: "p", Kind: "savings", Nature: "asset", Class: "cash", Currency: "USD"}
	v := checkin.View{Checkin: models.Checkin{ProfileID: "p", CheckedOn: "2026-11-30", Balances: []models.CheckinBalance{{AccountID: "a", Amount: 100000}}}}
	s := New(&fakeStore{}, fakeAccounts{a}, nil, fakeCheckins{v}, fakePacks{})
	scope, _ := models.NewScope("p")
	d, err := s.Distribution(context.Background(), scope)
	if err != nil || d.Total != 0 || d.LeftOut != 1 {
		t.Errorf("total %d, left out %d, %v", d.Total, d.LeftOut, err)
	}
}

// T-96.8: rows that do not add up to 10000 never reach the store.
func TestReplace_T96_08_SumCheck(t *testing.T) {
	st := &fakeStore{}
	s := New(st, fakeAccounts{models.Account{ID: "a", Kind: "nps"}}, nil, nil, fakePacks{})
	ctx := context.Background()
	for name, rows := range map[string][]models.AssetShare{
		"short": {{AssetClass: Equity, ShareBP: 6000}, {AssetClass: Debt, ShareBP: 3000}},
		"over":  {{AssetClass: Equity, ShareBP: 6000}, {AssetClass: Debt, ShareBP: 5000}},
		"zero":  {{AssetClass: Equity, ShareBP: 0}},
	} {
		if err := s.replace(ctx, "a", rows); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.replace(ctx, "a", []models.AssetShare{{AssetClass: Equity, ShareBP: 6000}, {AssetClass: Debt, ShareBP: 4000}}); err != nil || st.set != 1 {
		t.Errorf("60/40: %v, %d writes", err, st.set)
	}
}
