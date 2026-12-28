package packyaml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

func kindByID(p models.Pack, id string) (models.Kind, bool) {
	for _, k := range p.Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return models.Kind{}, false
}

func embedded(t *testing.T) models.Pack {
	t.Helper()
	p, err := Source{}.Base()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBase_T2_01_Loads(t *testing.T) {
	p := embedded(t)
	if p.Market != "in" || p.BaseCurrency != "INR" {
		t.Fatalf("market=%q base=%q", p.Market, p.BaseCurrency)
	}
	for _, id := range []string{"savings", "credit_card", "fixed_deposit", "mutual_fund", "brokerage", "home_loan", "money_lent"} {
		if _, ok := kindByID(p, id); !ok {
			t.Errorf("kind %q missing", id)
		}
	}
}

func TestBase_T2_02_NatureAndClass(t *testing.T) {
	p := embedded(t)
	for _, k := range p.Kinds {
		if k.Nature == "" || k.Class == "" {
			t.Errorf("kind %q has empty nature/class", k.ID)
		}
	}
	ml, _ := kindByID(p, "money_lent")
	if ml.Nature != "asset" || ml.Class != "receivable" {
		t.Errorf("money_lent = %+v", ml)
	}
	br, _ := kindByID(p, "brokerage")
	if br.Nature != "asset" || br.Class != "cash" {
		t.Errorf("brokerage = %+v", br)
	}
	mf, _ := kindByID(p, "mutual_fund")
	if mf.RequiresParent != "brokerage" || mf.Catalogue != "mf" {
		t.Errorf("mutual_fund = %+v", mf)
	}
}

func TestBase_T2_03_SeedCategories(t *testing.T) {
	p := embedded(t)
	has := func(typ, name string) bool {
		for _, c := range p.Categories {
			if c.Type == typ && c.Name == name {
				return true
			}
		}
		return false
	}
	for _, n := range []string{"Interest", "Dividends", "Salary"} {
		if !has("income", n) {
			t.Errorf("income %q missing", n)
		}
	}
	if !has("expense", "Groceries") {
		t.Error("expense Groceries missing")
	}
}

const head = "market: in\nbase_currency: INR\ncategories:\n  income: [Salary]\n  expense: [Rent]\n"

func TestParse_T2_04_ErrorsNameFileLineField(t *testing.T) {
	// missing nature on the second kind, which starts on line 8
	src := head + `kinds:
  - id: savings
    label: Savings
    nature: asset
    class: cash
  - id: broken
    label: Broken
    class: cash
`
	_, err := parsePack("in.yaml", []byte(src))
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{"in.yaml", ":11", "kinds[1].nature"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	// broken YAML syntax
	_, err = parsePack("in.yaml", []byte("market: [in\nkinds: x"))
	if err == nil || !strings.Contains(err.Error(), "in.yaml") || !strings.Contains(err.Error(), "line") {
		t.Errorf("syntax error = %v", err)
	}

	// unknown key
	_, err = parsePack("in.yaml", []byte(head+"kinds:\n  - id: a\n    label: A\n    nature: asset\n    class: cash\n    colour: red\n"))
	if err == nil || !strings.Contains(err.Error(), "colour") {
		t.Errorf("unknown key error = %v", err)
	}
}

func TestParse_T2_05_UnknownClass(t *testing.T) {
	src := head + "kinds:\n  - id: a\n    label: A\n    nature: asset\n    class: banana\n"
	_, err := parsePack("in.yaml", []byte(src))
	if err == nil || !strings.Contains(err.Error(), "kinds[0].class") {
		t.Fatalf("err = %v", err)
	}
}

func TestParse_Rules(t *testing.T) {
	bad := map[string]string{
		"liability investment": "id: a\n    label: A\n    nature: liability\n    class: investment",
		"receivable liability": "id: a\n    label: A\n    nature: liability\n    class: receivable",
		"parent on cash":       "id: a\n    label: A\n    nature: asset\n    class: cash\n    requires_parent: brokerage",
		"bad catalogue":        "id: a\n    label: A\n    nature: asset\n    class: cash\n    catalogue: stocks",
	}
	for name, kind := range bad {
		if _, err := parsePack("in.yaml", []byte(head+"kinds:\n  - "+kind+"\n")); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestOverlay_Load(t *testing.T) {
	// missing file = empty overlay
	o, err := Source{OverlayPath: filepath.Join(t.TempDir(), "overlay.yaml")}.Overlay()
	if err != nil || len(o.Kinds) != 0 || len(o.RemoveKinds) != 0 {
		t.Fatalf("missing: %+v %v", o, err)
	}
	path := filepath.Join(t.TempDir(), "overlay.yaml")
	os.WriteFile(path, []byte("kinds:\n  - id: savings\n    label: My savings\n    nature: asset\n    class: cash\nremove_kinds: [gold]\n"), 0o600)
	o, err = Source{OverlayPath: path}.Overlay()
	if err != nil || len(o.Kinds) != 1 || o.Kinds[0].Label != "My savings" || o.RemoveKinds[0] != "gold" {
		t.Fatalf("overlay: %+v %v", o, err)
	}
}

func TestTags_T35_01(t *testing.T) {
	p := embedded(t)
	want := "Salary Expenses Savings Emergency Investment Retirement Tax saving Education Home Lent Travel Entertainment Dining Groceries Shopping Bills"
	if got := strings.Join(p.Tags, " "); got != want {
		t.Fatalf("tags = %q", got)
	}
	for name, tags := range map[string]string{"duplicate": "[Home, home]", "empty": `[Home, ""]`} {
		src := head + "kinds:\n  - {id: a, label: A, nature: asset, class: cash}\ntags: " + tags + "\n"
		if _, err := parsePack("in.yaml", []byte(src)); err == nil || !strings.Contains(err.Error(), "tags[1]") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// T-96.1: asset_class and mf_categories take only the five classes; the India pack loads with both.
func TestParse_T96_01_AssetClass(t *testing.T) {
	head := "market: in\nbase_currency: INR\n"
	kind := "kinds:\n  - {id: fd, label: FD, nature: asset, class: investment, asset_class: %s}\n"
	if _, err := parsePack("in.yaml", []byte(head+strings.Replace(kind, "%s", "stocks", 1))); err == nil || !strings.Contains(err.Error(), "asset_class") {
		t.Errorf("bad kind asset_class: %v", err)
	}
	if _, err := parsePack("in.yaml", []byte(head+strings.Replace(kind, "%s", "debt", 1))); err != nil {
		t.Errorf("good kind asset_class: %v", err)
	}
	_, err := parsePack("in.yaml", []byte(head+"kinds: []\nmf_categories:\n  Arbitrage Fund: bonds\n"))
	if err == nil || !strings.Contains(err.Error(), "mf_categories.Arbitrage Fund") {
		t.Errorf("bad mf_categories value: %v", err)
	}
	p := embedded(t)
	fd, _ := kindByID(p, "fixed_deposit")
	nps, _ := kindByID(p, "nps")
	if fd.AssetClass != "debt" || nps.AssetClass != "" || p.MFCategories["Arbitrage Fund"] != "debt" || p.MFCategories["FoF Overseas"] != "intl_equity" {
		t.Errorf("india pack: fd=%q nps=%q map=%v", fd.AssetClass, nps.AssetClass, p.MFCategories)
	}
}
