// Package csvexport writes export tables as CSV (D-019): UTF-8, no BOM, "\n" line ends,
// the header row first even when there are no rows.
package csvexport

import (
	"encoding/csv"
	"io"
)

type Encoder struct{}

func (Encoder) Write(w io.Writer, header []string, rows [][]string) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	if err := cw.WriteAll(rows); err != nil { // WriteAll flushes
		return err
	}
	return cw.Error()
}
