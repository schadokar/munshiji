// Command catalogue builds catalogue/in/*.csv from the AMFI NAV file and the
// hand-curated lists in catalogue/in/src (D-055). Dev-time only; the product never imports it.
package main

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const amfiURL = "https://www.amfiindia.com/spages/NAVAll.txt"

var header = []string{"code", "isin", "name", "extra", "scheme_type", "category"}

func main() {
	amfi := flag.String("amfi", amfiURL, "AMFI NAVAll.txt: file path or URL")
	version := flag.String("version", time.Now().Format("2006.01.02"), "snapshot version")
	src := flag.String("src", "catalogue/in/src", "hand-curated banks.csv and brokerages.csv")
	out := flag.String("out", "catalogue/in", "output directory")
	flag.Parse()

	r, err := open(*amfi)
	if err == nil {
		defer r.Close()
		err = build(r, *src, *out, *version)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "catalogue:", err)
		os.Exit(1)
	}
}

func open(p string) (io.ReadCloser, error) {
	if !strings.HasPrefix(p, "http") {
		return os.Open(p)
	}
	resp, err := http.Get(p)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", p, resp.Status)
	}
	return resp.Body, nil
}

type row struct{ code, isin, name, extra, schemeType, category string }

func build(amfi io.Reader, srcDir, outDir, version string) error {
	mf, err := parseAMFI(amfi)
	if err != nil {
		return err
	}
	for _, f := range []string{"banks", "brokerages"} {
		rows, err := readList(filepath.Join(srcDir, f+".csv"))
		if err != nil {
			return err
		}
		if err := write(filepath.Join(outDir, f+".csv"), rows); err != nil {
			return err
		}
	}
	if err := write(filepath.Join(outDir, "mf.csv"), mf); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "VERSION"), []byte(version+"\n"), 0o644)
}

// readList reads a hand-curated "code,name" file.
func readList(path string) ([]row, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var rows []row
	for i, r := range recs[1:] {
		if len(r) != 2 || r[0] == "" || r[1] == "" {
			return nil, fmt.Errorf("%s: line %d: want code,name", path, i+2)
		}
		rows = append(rows, row{code: r[0], name: r[1]})
	}
	return rows, nil
}

// schemeTypes maps the type word of an AMFI category header to scheme_type (D-143).
var schemeTypes = map[string]string{
	"Equity": "equity", "Debt": "debt", "Hybrid": "hybrid", "Solution Oriented": "solution", "Other": "other",
	"Income/Debt Oriented": "debt", // older AMFI wording for debt funds
}

// parseCategory splits the inside of "Open Ended Schemes(<Type> Scheme - <Category>)". A known type word
// gives (scheme_type, text after " - "); otherwise (e.g. "Index Funds - Equity Funds", "Income") the type is
// empty and the whole text is the category, so no information is lost. Inner spaces are collapsed.
func parseCategory(inner string) (schemeType, category string) {
	inner = strings.Join(strings.Fields(inner), " ")
	typ, cat, ok := strings.Cut(inner, " - ")
	if ok {
		typ = strings.TrimSpace(strings.TrimSuffix(typ, "**"))                   // "Solution Oriented Schemes **"
		typ = strings.TrimSuffix(strings.TrimSuffix(typ, " Schemes"), " Scheme") // AMFI writes both
		if t, known := schemeTypes[typ]; known {
			return t, cat
		}
	}
	return "", inner
}

// parseAMFI keeps Direct + Growth schemes. AMFI has no plan field in older files, so the
// filter runs on name + plan + option together. The AMC and the category are the last header lines seen.
func parseAMFI(r io.Reader) ([]row, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var rows []row
	var amc, schemeType, category string
	var headers int
	cols := map[string]int{}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "Scheme Code;"):
			for i, c := range strings.Split(line, ";") {
				cols[strings.TrimSpace(c)] = i
			}
		case !strings.Contains(line, ";"):
			if i := strings.Index(line, "Schemes("); i >= 0 && strings.HasSuffix(line, ")") {
				schemeType, category = parseCategory(line[i+len("Schemes(") : len(line)-1])
				headers++
			} else {
				amc = line
			}
		default:
			f := strings.Split(line, ";")
			get := func(h string) string {
				if i, ok := cols[h]; ok && i < len(f) {
					return strings.TrimSpace(f[i])
				}
				return ""
			}
			code, name := f[0], get("Scheme Name")
			if len(cols) == 0 {
				return nil, errors.New("amfi: data before the header line")
			}
			if code == "" || name == "" || seen[code] {
				continue
			}
			plan, option := get("Plan"), get("Option")
			full := name
			if plan != "" || option != "" {
				full = name + " - " + plan + " - " + option
			}
			if !wanted(full) {
				continue
			}
			isin := get("ISIN Div Payout/ ISIN Growth")
			if isin == "-" {
				isin = ""
			}
			seen[code] = true
			rows = append(rows, row{code, isin, full, amc, schemeType, category})
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("amfi: no Direct Growth schemes found; format changed?")
	}
	if headers == 0 {
		return nil, errors.New("amfi: no category headers (Open Ended Schemes(...)) found; format changed?")
	}
	return rows, nil
}

func wanted(name string) bool {
	if !strings.Contains(name, "Direct") || !strings.Contains(name, "Growth") {
		return false
	}
	for _, bad := range []string{"IDCW", "Dividend", "Regular", "Bonus"} {
		if strings.Contains(name, bad) {
			return false
		}
	}
	return true
}

func write(path string, rows []row) error {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].name != rows[j].name {
			return rows[i].name < rows[j].name
		}
		return rows[i].code < rows[j].code
	})
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.Write(header)
	for _, r := range rows {
		w.Write([]string{r.code, r.isin, r.name, r.extra, r.schemeType, r.category})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
