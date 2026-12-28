// Package catalogue embeds the market catalogue snapshot built by tools/catalogue (D-055).
package catalogue

import (
	"embed"
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/schadokar/munshiji/internal/models"
)

//go:embed in/banks.csv in/brokerages.csv in/mf.csv in/VERSION
var files embed.FS

// Embedded is the snapshot compiled into the binary (India only in v1).
type Embedded struct{}

func (Embedded) Snapshot() (models.CatalogueSnapshot, error) {
	v, err := files.ReadFile("in/VERSION")
	if err != nil {
		return models.CatalogueSnapshot{}, err
	}
	snap := models.CatalogueSnapshot{Market: "in", Version: strings.TrimSpace(string(v))}
	for _, t := range []struct{ file, typ string }{{"banks", "bank"}, {"brokerages", "brokerage"}, {"mf", "mf"}} {
		f, err := files.Open("in/" + t.file + ".csv")
		if err != nil {
			return snap, err
		}
		recs, err := csv.NewReader(f).ReadAll() // columns: code,isin,name,extra,scheme_type,category
		f.Close()
		if err != nil {
			return snap, fmt.Errorf("%s.csv: %w", t.file, err)
		}
		for _, r := range recs[1:] {
			snap.Items = append(snap.Items, models.CatalogueItem{
				ID: "in:" + t.typ + ":" + r[0], Market: "in", Type: t.typ,
				Code: r[0], ISIN: r[1], Name: r[2], Extra: r[3], SchemeType: r[4], Category: r[5], Active: true,
			})
		}
	}
	return snap, nil
}
