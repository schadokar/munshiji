package handlers

import (
	"context"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
)

// assetMixCard is the Dashboard card from each profile's latest check-in (D-143); nil when nothing is counted.
func (s *Server) assetMixCard(ctx context.Context, scope models.Scope) (*view.AssetMixCard, error) {
	d, err := s.AssetMix.Distribution(ctx, scope)
	if err != nil || d.Total <= 0 {
		return nil, err
	}
	card := &view.AssetMixCard{LeftOut: d.LeftOut}
	for _, sl := range d.Slices {
		if sl.Total == 0 {
			continue
		}
		ms := view.MixSlice{Class: sl.Class, Name: view.ClassLabel(sl.Class), Colour: view.ClassColour[sl.Class], Total: sl.Total, Pct: pctOf(sl.BP)}
		for _, h := range sl.Accounts {
			ms.Holdings = append(ms.Holdings, view.MixHolding{ID: string(h.AccountID), Name: h.Name, Value: h.Value,
				SetClass: sl.Class == assetmix.Unclassified && assetmix.CanSet(h.Kind)})
		}
		card.Slices = append(card.Slices, ms)
		card.Donut = append(card.Donut, view.MixPoint{Name: ms.Name, Value: sl.Total, Colour: ms.Colour, Class: sl.Class})
	}
	return card, nil
}

// assetMixChart is the mix for every month from..to (YYYY-MM, as the Reports table shows them); nil when nothing is counted.
func (s *Server) assetMixChart(ctx context.Context, scope models.Scope, from, to time.Time) (*view.MixChart, error) {
	n := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month()) + 1
	hist, err := s.AssetMix.History(ctx, scope, to.Format("2006-01"), n)
	if err != nil {
		return nil, err
	}
	ch := &view.MixChart{}
	counted := false
	for _, d := range hist {
		t, _ := time.Parse("2006-01", d.Month)
		ch.Labels = append(ch.Labels, t.Format("Jan 06"))
		counted = counted || d.Total > 0
		for i, sl := range d.Slices {
			if len(ch.Series) <= i {
				ch.Series = append(ch.Series, view.ChartSeries{Name: view.ClassLabel(sl.Class), Colour: view.ClassColour[sl.Class]})
			}
			ch.Series[i].Data = append(ch.Series[i].Data, sl.Total)
		}
	}
	if !counted {
		return nil, nil
	}
	return ch, nil
}
