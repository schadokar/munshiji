package handlers

import (
	"net/http"
	"strings"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

var (
	natureOpts     = []view.Pair{{K: "asset", V: "Asset"}, {K: "liability", V: "Liability"}}
	classOpts      = []view.Pair{{K: "cash", V: "Cash"}, {K: "investment", V: "Investment"}, {K: "loan", V: "Loan"}, {K: "receivable", V: "Receivable"}}
	assetClassOpts = []view.Pair{{K: "", V: "None"}, {K: "equity", V: "Equity"}, {K: "intl_equity", V: "International equity"}, {K: "debt", V: "Debt"}, {K: "gold", V: "Gold"}, {K: "cash", V: "Cash"}}
)

func label(opts []view.Pair, key string) string {
	for _, o := range opts {
		if o.K == key {
			return o.V
		}
	}
	return key
}

// kindRows lists every kind for Settings › Account kinds: built-in ones read-only, yours with controls.
func (s *Server) kindRows(r *http.Request) ([]view.SetRow, error) {
	all, err := s.Kinds.List(r.Context())
	if err != nil {
		return nil, err
	}
	var rows []view.SetRow
	for _, k := range all {
		meta := label(natureOpts, k.Nature) + " · " + strings.ToLower(label(classOpts, k.Class))
		row := view.SetRow{Name: k.Label, Meta: meta, Archived: k.Archived, Builtin: k.Source == "pack"}
		if !row.Builtin {
			used, err := s.Kinds.Used(r.Context(), k.ID)
			if err != nil {
				return nil, err
			}
			row.Hidden = []view.Pair{{K: "id", V: k.ID}}
			row.EditHref, row.ArchiveAction = "/settings/drawer?kind=kind&id="+k.ID, "/settings/kinds/archive"
			if used {
				row.Meta += " · in use"
			} else {
				row.DeleteAction = "/settings/kinds/delete"
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// kindDrawer is the add form, or the edit form of the kind with this id. Nature, class and
// asset class are locked while an account uses the kind.
func (s *Server) kindDrawer(r *http.Request, id string) (view.SettingsDrawer, error) {
	d := view.SettingsDrawer{Title: "Add account kind", Action: "/settings/kinds", ShowName: true, NameLabel: "Label"}
	k := models.Kind{Nature: "asset", Class: "cash"}
	locked := false
	if id != "" {
		all, err := s.Kinds.List(r.Context())
		if err != nil {
			return d, err
		}
		found := false
		for _, o := range all {
			if o.ID == id && o.Source == "user" {
				k, found = o, true
			}
		}
		if !found {
			return d, models.ErrNotFound
		}
		if locked, err = s.Kinds.Used(r.Context(), id); err != nil {
			return d, err
		}
		d.Title, d.Hidden = "Edit account kind", []view.Pair{{K: "id", V: id}}
	}
	return kindForm(d, k, locked), nil
}

func kindForm(d view.SettingsDrawer, k models.Kind, locked bool) view.SettingsDrawer {
	d.Name = k.Label
	d.Kind = &view.KindForm{Locked: locked, Selects: []view.KindSelect{
		{Name: "nature", Label: "Nature", Value: k.Nature, Opts: natureOpts},
		{Name: "class", Label: "Class", Value: k.Class, Opts: classOpts},
		{Name: "asset_class", Label: "Asset class (optional)", Value: k.AssetClass, Opts: assetClassOpts},
	}}
	return d
}

func (s *Server) saveKind(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	k := models.Kind{ID: r.PostFormValue("id"), Label: strings.TrimSpace(r.PostFormValue("name")), Nature: r.PostFormValue("nature"),
		Class: r.PostFormValue("class"), AssetClass: r.PostFormValue("asset_class")}
	var err error
	d := view.SettingsDrawer{Title: "Add account kind", Action: "/settings/kinds", ShowName: true, NameLabel: "Label"}
	if k.ID == "" {
		_, err = s.Kinds.Add(r.Context(), c.Login.ID, k)
	} else {
		d.Title, d.Hidden = "Edit account kind", []view.Pair{{K: "id", V: k.ID}}
		err = s.Kinds.Edit(r.Context(), c.Login.ID, k)
	}
	switch {
	case err == nil:
		return redirect(w, r, "/settings/kinds")
	case refused(err):
		locked := false
		if k.ID != "" {
			locked, _ = s.Kinds.Used(r.Context(), k.ID)
		}
		return s.drawerError(w, kindForm(d, k, locked), "name", err)
	}
	return err
}

func (s *Server) archiveKind(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	err := setArchived(r, func(id models.ID, archive bool) error {
		if archive {
			return s.Kinds.Archive(r.Context(), c.Login.ID, string(id))
		}
		return s.Kinds.Unarchive(r.Context(), c.Login.ID, string(id))
	})
	return s.kindDone(w, r, c, err)
}

func (s *Server) deleteKind(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	return s.kindDone(w, r, c, s.Kinds.Delete(r.Context(), c.Login.ID, r.PostFormValue("id")))
}

// kindDone goes back to the list, showing a refusal (a name clash, a kind in use) above it.
func (s *Server) kindDone(w http.ResponseWriter, r *http.Request, c *reqCtx, err error) error {
	if refused(err) {
		return s.renderSettings(w, r, c, http.StatusConflict, "kinds", func(p *view.SettingsPage) { p.Error = cleanMessage(err) })
	}
	if err != nil {
		return err
	}
	return redirect(w, r, "/settings/kinds")
}
