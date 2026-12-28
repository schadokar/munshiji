// Package packyaml loads the embedded market pack and the user overlay (D-008, D-010, D-016).
// Errors read "file:line: path: problem".
package packyaml

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/packs"
)

// Source reads the embedded India pack and, if present, the overlay file.
type Source struct{ OverlayPath string }

func (s Source) Base() (models.Pack, error) { return parsePack("in.yaml", packs.In) }

// Overlay returns an empty overlay when the file does not exist.
func (s Source) Overlay() (models.Overlay, error) {
	data, err := os.ReadFile(s.OverlayPath)
	if errors.Is(err, fs.ErrNotExist) || s.OverlayPath == "" {
		return models.Overlay{}, nil
	}
	if err != nil {
		return models.Overlay{}, err
	}
	return parseOverlay(s.OverlayPath, data)
}

// doc carries the file name for error messages.
type doc struct{ file string }

func (d doc) errf(n *yaml.Node, path, format string, a ...any) error {
	return fmt.Errorf("%s:%d: %s: %s", d.file, n.Line, path, fmt.Sprintf(format, a...))
}

// root parses data and returns its top-level mapping. YAML syntax errors already carry a line.
func (d doc) root(data []byte, allowed ...string) (map[string]*yaml.Node, *yaml.Node, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", d.file, err)
	}
	if len(n.Content) == 0 {
		return nil, nil, fmt.Errorf("%s: empty file", d.file)
	}
	m, err := d.mapping(n.Content[0], "(top level)", allowed...)
	return m, n.Content[0], err
}

// mapping returns key -> value nodes and rejects unknown keys.
func (d doc) mapping(n *yaml.Node, path string, allowed ...string) (map[string]*yaml.Node, error) {
	if n.Kind != yaml.MappingNode {
		return nil, d.errf(n, path, "expected a mapping")
	}
	m := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i]
		if !slices.Contains(allowed, k.Value) {
			return nil, d.errf(k, path+"."+k.Value, "unknown key")
		}
		m[k.Value] = n.Content[i+1]
	}
	return m, nil
}

func (d doc) str(m map[string]*yaml.Node, parent *yaml.Node, path, key string, required bool) (string, error) {
	v, ok := m[key]
	if !ok {
		if required {
			return "", d.errf(parent, path+"."+key, "required")
		}
		return "", nil
	}
	if v.Kind != yaml.ScalarNode || v.Value == "" {
		return "", d.errf(v, path+"."+key, "expected a non-empty text value")
	}
	return v.Value, nil
}

func (d doc) list(n *yaml.Node, path string) ([]*yaml.Node, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, d.errf(n, path, "expected a list")
	}
	return n.Content, nil
}

func (d doc) oneOf(m map[string]*yaml.Node, path, key, val string, allowed ...string) error {
	if val != "" && !slices.Contains(allowed, val) {
		return d.errf(m[key], path+"."+key, "unknown value %q (want one of %v)", val, allowed)
	}
	return nil
}

// assetClasses are the stored asset classes (D-143).
var assetClasses = []string{"equity", "intl_equity", "debt", "gold", "cash"}

// mfCategories reads the catalogue category -> asset class map.
func (d doc) mfCategories(n *yaml.Node) (map[string]string, error) {
	if n.Kind != yaml.MappingNode {
		return nil, d.errf(n, "mf_categories", "expected a mapping")
	}
	out := map[string]string{}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !slices.Contains(assetClasses, v.Value) {
			return nil, d.errf(v, "mf_categories."+k.Value, "unknown value %q (want one of %v)", v.Value, assetClasses)
		}
		out[k.Value] = v.Value
	}
	return out, nil
}

func (d doc) kinds(n *yaml.Node) ([]models.Kind, error) {
	items, err := d.list(n, "kinds")
	if err != nil {
		return nil, err
	}
	var out []models.Kind
	seen := map[string]bool{}
	for i, it := range items {
		path := fmt.Sprintf("kinds[%d]", i)
		m, err := d.mapping(it, path, "id", "label", "nature", "class", "catalogue", "requires_parent", "asset_class")
		if err != nil {
			return nil, err
		}
		var k models.Kind
		for _, f := range []struct {
			dst *string
			key string
			req bool
		}{{&k.ID, "id", true}, {&k.Label, "label", true}, {&k.Nature, "nature", true},
			{&k.Class, "class", true}, {&k.Catalogue, "catalogue", false}, {&k.RequiresParent, "requires_parent", false}, {&k.AssetClass, "asset_class", false}} {
			if *f.dst, err = d.str(m, it, path, f.key, f.req); err != nil {
				return nil, err
			}
		}
		if err := errors.Join(
			d.oneOf(m, path, "nature", k.Nature, "asset", "liability"),
			d.oneOf(m, path, "class", k.Class, "cash", "investment", "loan", "receivable"),
			d.oneOf(m, path, "catalogue", k.Catalogue, "bank", "brokerage", "mf", "stock"),
			d.oneOf(m, path, "asset_class", k.AssetClass, assetClasses...),
		); err != nil {
			return nil, err
		}
		switch {
		case seen[k.ID]:
			return nil, d.errf(m["id"], path+".id", "duplicate kind %q", k.ID)
		case k.Nature == "liability" && k.Class != "cash" && k.Class != "loan":
			return nil, d.errf(m["class"], path+".class", "a liability must be cash or loan")
		case k.Class == "receivable" && k.Nature != "asset":
			return nil, d.errf(m["class"], path+".class", "receivable must be an asset")
		case k.RequiresParent != "" && k.Class != "investment":
			return nil, d.errf(m["requires_parent"], path+".requires_parent", "only investment kinds can have a parent")
		}
		seen[k.ID] = true
		out = append(out, k)
	}
	return out, nil
}

func (d doc) categories(n *yaml.Node) ([]models.Category, error) {
	m, err := d.mapping(n, "categories", "income", "expense")
	if err != nil {
		return nil, err
	}
	var out []models.Category
	for _, typ := range []string{"income", "expense"} {
		if m[typ] == nil {
			continue
		}
		items, err := d.list(m[typ], "categories."+typ)
		if err != nil {
			return nil, err
		}
		for i, it := range items {
			if it.Kind != yaml.ScalarNode || it.Value == "" {
				return nil, d.errf(it, fmt.Sprintf("categories.%s[%d]", typ, i), "expected a name")
			}
			out = append(out, models.Category{Name: it.Value, Type: typ})
		}
	}
	return out, nil
}

// tags reads the account tag names; empty and case-insensitive duplicates are refused (D-071).
func (d doc) tags(n *yaml.Node) ([]string, error) {
	items, err := d.list(n, "tags")
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for i, it := range items {
		path := fmt.Sprintf("tags[%d]", i)
		if it.Kind != yaml.ScalarNode || it.Value == "" {
			return nil, d.errf(it, path, "expected a name")
		}
		key := strings.ToLower(it.Value)
		if seen[key] {
			return nil, d.errf(it, path, "duplicate tag %q", it.Value)
		}
		seen[key] = true
		out = append(out, it.Value)
	}
	return out, nil
}

func parsePack(file string, data []byte) (models.Pack, error) {
	d := doc{file}
	m, top, err := d.root(data, "market", "base_currency", "kinds", "categories", "tags", "mf_categories")
	if err != nil {
		return models.Pack{}, err
	}
	var p models.Pack
	if p.Market, err = d.str(m, top, "", "market", true); err != nil {
		return p, err
	}
	cur, err := d.str(m, top, "", "base_currency", true)
	if err != nil {
		return p, err
	}
	p.BaseCurrency = models.Currency(cur)
	if m["kinds"] == nil {
		return p, d.errf(top, "kinds", "required")
	}
	if p.Kinds, err = d.kinds(m["kinds"]); err != nil {
		return p, err
	}
	if m["categories"] != nil {
		if p.Categories, err = d.categories(m["categories"]); err != nil {
			return p, err
		}
	}
	if m["tags"] != nil {
		if p.Tags, err = d.tags(m["tags"]); err != nil {
			return p, err
		}
	}
	if m["mf_categories"] != nil {
		p.MFCategories, err = d.mfCategories(m["mf_categories"])
	}
	return p, err
}

func parseOverlay(file string, data []byte) (models.Overlay, error) {
	d := doc{file}
	m, _, err := d.root(data, "kinds", "remove_kinds")
	if err != nil {
		return models.Overlay{}, err
	}
	var o models.Overlay
	if m["kinds"] != nil {
		if o.Kinds, err = d.kinds(m["kinds"]); err != nil {
			return o, err
		}
	}
	if m["remove_kinds"] != nil {
		items, err := d.list(m["remove_kinds"], "remove_kinds")
		if err != nil {
			return o, err
		}
		for i, it := range items {
			if it.Kind != yaml.ScalarNode || it.Value == "" {
				return o, d.errf(it, fmt.Sprintf("remove_kinds[%d]", i), "expected a kind id")
			}
			o.RemoveKinds = append(o.RemoveKinds, it.Value)
		}
	}
	return o, nil
}
