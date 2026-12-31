package handlers

import (
	"archive/zip"
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
)

// asMember is the same server with a browser signed in as the member login.
func (e *env) asMember() *env {
	m := newAnon(e)
	if resp, _ := m.post("/login", url.Values{"username": {"maya"}, "password": {pw}}); resp.StatusCode != http.StatusSeeOther {
		e.t.Fatalf("member login = %d", resp.StatusCode)
	}
	return m
}

func menuKeys(d *goquery.Document) string {
	return strings.Join(d.Find(`[data-testid=set-menu] a`).Map(func(_ int, s *goquery.Selection) string { return s.AttrOr("data-key", "") }), ",")
}

func TestSettings_MenuByRole(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/settings")
	if menuKeys(d) != "mylogin,profiles,tags,categories,kinds,logins,backup,market" || d.Find(`.setpanel h2`).First().Text() != "Profiles" {
		t.Errorf("owner menu = %s", menuKeys(d))
	}
	m := e.asMember()
	d, _ = m.page("/settings/mylogin")
	if menuKeys(d) != "mylogin,profiles,tags,categories,market" { // owner-only sections are hidden, not disabled
		t.Errorf("member menu = %s", menuKeys(d))
	}
	if resp, _ := e.get("/settings/nope"); resp.StatusCode != 404 {
		t.Errorf("unknown section = %d", resp.StatusCode)
	}
}

// Every owner route refuses a member with 403 (T-13.5).
func TestSettings_T13_05_OwnerRoutesRefuseMembers(t *testing.T) {
	e := newSeeded(t)
	m := e.asMember()
	for _, p := range []string{"/settings/logins", "/settings/backup", "/settings/backup/download", "/settings/backup/export?from=2027-01&to=2027-02",
		"/settings/kinds", "/settings/drawer?kind=kind", "/settings/drawer?kind=login", "/settings/drawer?kind=reset&username=maya"} {
		if resp, _ := m.get(p); resp.StatusCode != http.StatusForbidden {
			t.Errorf("member GET %s = %d", p, resp.StatusCode)
		}
		if resp, _ := e.get(p); resp.StatusCode != http.StatusOK {
			t.Errorf("owner GET %s = %d", p, resp.StatusCode)
		}
	}
	for _, p := range []string{"/settings/logins", "/settings/logins/reset", "/settings/logins/remove", "/settings/kinds", "/settings/kinds/archive", "/settings/kinds/delete", "/settings/backup/auto", "/settings/backup/restore"} {
		if resp, _ := m.post(p, url.Values{"username": {"shubham"}}); resp.StatusCode != http.StatusForbidden {
			t.Errorf("member POST %s = %d", p, resp.StatusCode)
		}
	}
	// and the member's own sections work
	for _, p := range []string{"/settings/mylogin", "/settings/profiles", "/settings/tags", "/settings/categories", "/settings/market"} {
		if resp, _ := m.get(p); resp.StatusCode != http.StatusOK {
			t.Errorf("member GET %s = %d", p, resp.StatusCode)
		}
	}
}

func TestSettings_MyLogin(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/settings/mylogin")
	if !strings.Contains(text(d, `.card-h .muted`), "shubham · owner") || !strings.Contains(text(d, `[data-testid=sessions]`), "1 browser") {
		t.Errorf("header = %q sessions = %q", text(d, `.card-h .muted`), text(d, `[data-testid=sessions]`))
	}
	other := newAnon(e) // a second browser for the same login
	other.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	if d, _ = e.page("/settings/mylogin"); !strings.Contains(text(d, `[data-testid=sessions]`), "2 browsers") {
		t.Errorf("sessions = %q", text(d, `[data-testid=sessions]`))
	}
	for name, f := range map[string]url.Values{
		"wrong current": {"current": {"wrong-password-1"}, "new": {"another-pass-1"}, "confirm": {"another-pass-1"}},
		"mismatch":      {"current": {pw}, "new": {"another-pass-1"}, "confirm": {"different-pass1"}},
		"too short":     {"current": {pw}, "new": {"short"}, "confirm": {"short"}},
		"blank":         {"current": {""}, "new": {"another-pass-1"}, "confirm": {"another-pass-1"}},
	} {
		resp, body := e.post("/settings/mylogin/password", f)
		if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=error]`).Length() != 1 {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
		if name == "blank" && !strings.Contains(body, "Fill in all three fields") {
			t.Error("blank current has no fill-in message")
		}
	}
	// sign out the other browser only
	if resp, _ := e.post("/settings/mylogin/signout-others", nil); resp.Header.Get("Location") != "/settings/mylogin?others=1" {
		t.Fatalf("sign out others = %d", resp.StatusCode)
	}
	if resp, _ := other.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("the other browser is still signed in")
	}
	if resp, _ := e.get("/"); resp.StatusCode != 200 {
		t.Error("this browser was signed out too")
	}
	// change the password: this session stays, the old password stops working
	third := newAnon(e)
	third.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	resp, _ := e.post("/settings/mylogin/password", url.Values{"current": {pw}, "new": {"another-pass-1"}, "confirm": {"another-pass-1"}})
	if resp.Header.Get("Location") != "/settings/mylogin?changed=1" {
		t.Fatalf("change = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := third.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("another session survived the password change")
	}
	if resp, _ := e.get("/"); resp.StatusCode != 200 {
		t.Error("the current session was ended by its own password change")
	}
	if resp, _ := newAnon(e).post("/login", url.Values{"username": {"shubham"}, "password": {pw}}); resp.StatusCode != http.StatusUnauthorized {
		t.Error("the old password still works")
	}
}

func rowNames(d *goquery.Document) []string {
	return d.Find(`[data-testid=set-row] b`).Map(func(_ int, s *goquery.Selection) string { return s.Text() })
}

func TestSettings_ProfilesTagsCategories(t *testing.T) {
	e := newSeeded(t)
	// profiles: meta, add, duplicate, rename, archive and unarchive
	d, _ := e.page("/settings/profiles")
	if got := strings.Join(rowNames(d), ","); got != "Shubham,Priya" { // creation order
		t.Fatalf("profiles = %s", got)
	}
	if meta := d.Find(`[data-testid=set-row]`).First().Find("small").Text(); meta != "7 accounts · last check-in 28 Feb" {
		t.Errorf("Shubham meta = %q", meta)
	}
	if meta := d.Find(`[data-testid=set-row]`).Eq(1).Find("small").Text(); meta != "1 account · no check-in yet" {
		t.Errorf("Priya meta = %q", meta)
	}
	if resp, _ := e.post("/settings/profiles", url.Values{"name": {"Mom"}}); resp.StatusCode != 303 {
		t.Fatalf("add = %d", resp.StatusCode)
	}
	resp, body := e.post("/settings/profiles", url.Values{"name": {"mom"}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-name]`).Length() != 1 || !strings.Contains(body, `value="mom"`) {
		t.Errorf("duplicate = %d", resp.StatusCode)
	}
	ps, _ := e.deps.Household.ListProfiles(t.Context(), false)
	var momID string
	for _, p := range ps {
		if p.Name == "Mom" {
			momID = string(p.ID)
		}
	}
	d, _ = e.page("/settings/drawer?kind=profile&id=" + momID)
	if d.Find(`input[name=name]`).AttrOr("value", "") != "Mom" {
		t.Error("edit drawer lacks the name")
	}
	e.post("/settings/profiles", url.Values{"id": {momID}, "name": {"Mother"}})
	e.post("/settings/profiles/archive", url.Values{"id": {momID}, "archived": {"1"}})
	d, _ = e.page("/settings/profiles")
	if !strings.Contains(d.Find(`[data-testid=set-row]`).Text(), "archived Mar 2027") { // the clock reads 10 Mar 2027
		t.Errorf("archived profile meta = %q", d.Find(`[data-testid=set-row]`).Text())
	}
	if !strings.Contains(d.Find(`[data-testid=set-row]`).Text(), "Mother") || d.Find(`.pill.arch`).Length() != 1 {
		t.Error("rename or archive not shown")
	}
	// the archived profile leaves the Scope switcher (D-042)
	if d, _ = e.page("/"); strings.Contains(d.Find(`[data-testid=scope-menu]`).Text(), "Mother") {
		t.Error("archived profile still in the Scope switcher")
	}
	e.post("/settings/profiles/archive", url.Values{"id": {momID}, "archived": {"0"}})
	if d, _ = e.page("/"); !strings.Contains(d.Find(`[data-testid=scope-menu]`).Text(), "Mother") {
		t.Error("unarchived profile missing")
	}
	if resp, _ := e.post("/settings/profiles/archive", url.Values{"id": {"nope"}, "archived": {"1"}}); resp.StatusCode != 404 {
		t.Errorf("archive unknown = %d", resp.StatusCode)
	}

	// tags
	e.post("/settings/tags", url.Values{"name": {"holiday"}})
	if resp, _ := e.post("/settings/tags", url.Values{"name": {"HOLIDAY"}}); resp.StatusCode != 422 {
		t.Errorf("duplicate tag = %d", resp.StatusCode)
	}
	d, _ = e.page("/settings/tags")
	if len(rowNames(d)) != 17 || !slices.Contains(rowNames(d), "holiday") { // 16 pack tags (D-071) + holiday
		t.Fatalf("tags = %v", rowNames(d))
	}
	tags, _ := e.deps.Household.ListTags(t.Context(), true)
	tagID := string(tags[slices.IndexFunc(tags, func(g models.Tag) bool { return g.Name == "holiday" })].ID)
	e.post("/settings/tags", url.Values{"id": {tagID}, "name": {"trips"}})
	e.post("/accounts", url.Values{"current": {"5,000"}, "name": {"Wallet"}, "kind": {"cash_in_hand"}, "owner": {string(e.sir.ID)}, "tag": {"trips"}})
	d, _ = e.page("/settings/tags")
	if !slices.Contains(rowNames(d), "trips") || slices.Contains(rowNames(d), "holiday") || d.Find(`[data-testid=set-row]:contains("trips") small`).Text() != "1 account" {
		t.Errorf("tags after rename = %v %q", rowNames(d), d.Find(`[data-testid=set-row]:contains("trips") small`).Text())
	}
	e.post("/settings/tags/archive", url.Values{"id": {tagID}, "archived": {"1"}})
	if d, _ = e.page("/settings/tags"); d.Find(`.pill.arch`).Length() != 1 {
		t.Error("archived tag not marked")
	}

	// categories: two tabs, uses counted, same name once per type
	d, _ = e.page("/settings/categories")
	if !strings.Contains(strings.Join(rowNames(d), ","), "Groceries") || d.Find(`.seg a.on`).Text() != "Expense" {
		t.Errorf("expense tab = %v", rowNames(d))
	}
	for _, row := range d.Find(`[data-testid=set-row]`).EachIter() {
		if row.Find("b").Text() == "Groceries" && row.Find("small").Text() != "1 use" {
			t.Errorf("Groceries meta = %q", row.Find("small").Text())
		}
	}
	d, _ = e.page("/settings/categories?type=income")
	if !strings.Contains(strings.Join(rowNames(d), ","), "Salary") {
		t.Error("income tab lacks Salary")
	}
	if resp, _ := e.post("/settings/categories", url.Values{"name": {"Groceries"}, "type": {"income"}}); resp.StatusCode != 303 {
		t.Errorf("same name other type = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/categories", url.Values{"name": {"groceries"}, "type": {"expense"}}); resp.StatusCode != 422 {
		t.Errorf("duplicate category = %d", resp.StatusCode)
	}
	cats, _ := e.deps.Ledger.ListCategories(t.Context(), "expense", false)
	catID := ""
	for _, c := range cats {
		if c.Name == "Dining out" {
			catID = string(c.ID)
		}
	}
	e.post("/settings/categories", url.Values{"id": {catID}, "name": {"Eating out"}, "type": {"expense"}})
	e.post("/settings/categories/archive", url.Values{"id": {catID}, "type": {"expense"}, "archived": {"1"}})
	d, _ = e.page("/settings/categories")
	found := false
	for _, row := range d.Find(`[data-testid=set-row]`).EachIter() {
		if row.Find("b").Text() == "Eating out" {
			found = row.Find(".pill.arch").Length() == 1
		}
	}
	if !found {
		t.Error("renamed and archived category not shown")
	}
	// archived categories are not offered for new expenses
	_, body = e.get("/checkins/rows/expense?profile=" + string(e.sir.ID) + "&k=1")
	if strings.Contains(body, "Eating out") {
		t.Error("an archived category is offered on the check-in form")
	}
}

func TestSettings_Logins(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/settings/logins")
	rows := d.Find(`[data-testid=set-row]`)
	if rows.Length() != 2 || !strings.Contains(rows.First().Text(), "shubham") || !strings.Contains(rows.First().Text(), "owner") || !strings.Contains(rows.First().Text(), "reset via CLI only") {
		t.Fatalf("logins = %q", rows.Text())
	}
	if !strings.Contains(text(d, `[data-testid=cli-note]`), "munshiji reset-password shubham") {
		t.Errorf("cli note = %q", text(d, `[data-testid=cli-note]`))
	}
	resp, body := e.post("/settings/logins", url.Values{"username": {"Raj"}, "password": {"temporary-pass-1"}})
	if resp.StatusCode != 303 {
		t.Fatalf("add = %d", resp.StatusCode)
	}
	for name, f := range map[string]url.Values{"duplicate (any case)": {"username": {"RAJ"}, "password": {"temporary-pass-1"}}, "short password": {"username": {"sam"}, "password": {"short"}},
		"bad username": {"username": {"no spaces"}, "password": {"temporary-pass-1"}}} {
		resp, body = e.post("/settings/logins", f)
		if resp.StatusCode != 422 || (!strings.Contains(body, `data-testid="err-username"`) && !strings.Contains(body, `data-testid="err-password"`)) {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
	// reset ends the member's sessions
	raj := newAnon(e)
	raj.post("/login", url.Values{"username": {"raj"}, "password": {"temporary-pass-1"}})
	if resp, _ := raj.get("/"); resp.StatusCode != 200 {
		t.Fatal("raj cannot sign in")
	}
	if resp, _ := e.post("/settings/logins/reset", url.Values{"username": {"raj"}, "password": {"short"}}); resp.StatusCode != 422 {
		t.Errorf("reset with a short password = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/logins/reset", url.Values{"username": {"shubham"}, "password": {"temporary-pass-2"}}); resp.StatusCode != 422 {
		t.Errorf("resetting the owner = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/logins/reset", url.Values{"username": {"raj"}, "password": {"temporary-pass-2"}}); resp.StatusCode != 303 {
		t.Fatalf("reset = %d", resp.StatusCode)
	}
	if resp, _ := raj.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("raj's session survived the reset")
	}
	if resp, _ := newAnon(e).post("/login", url.Values{"username": {"raj"}, "password": {"temporary-pass-2"}}); resp.StatusCode != 303 {
		t.Error("raj cannot sign in with the new password")
	}
	// remove: not the owner, not unknown
	if resp, _ := e.post("/settings/logins/remove", url.Values{"username": {"shubham"}}); resp.StatusCode != 422 {
		t.Errorf("removing the owner = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/logins/remove", url.Values{"username": {"nobody"}}); resp.StatusCode != 404 {
		t.Errorf("removing an unknown login = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/logins/remove", url.Values{"username": {"raj"}}); resp.StatusCode != 303 {
		t.Errorf("remove = %d", resp.StatusCode)
	}
	if d, _ = e.page("/settings/logins"); d.Find(`[data-testid=set-row]`).Length() != 2 {
		t.Errorf("logins after removal = %d", d.Find(`[data-testid=set-row]`).Length())
	}
}

func readZipBody(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(data)
	}
	return out
}

func TestSettings_BackupAndExport(t *testing.T) {
	e := newSeeded(t)
	// backup now is a download of one zip
	resp, body := e.get("/settings/backup/download")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), `attachment; filename="munshiji-20270310-090000.zip"`) {
		t.Fatalf("download = %d %q %q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"))
	}
	files := readZipBody(t, []byte(body))
	if files["db.sqlite"] == "" || !strings.Contains(files["manifest.json"], `"app_version": "v-test"`) {
		t.Errorf("zip entries: %d, manifest %q", len(files), files["manifest.json"])
	}
	// the footer: never until a backup file exists, then its time
	d, _ := e.page("/accounts")
	if text(d, `[data-testid=backup]`) != "Last backup: never" || !strings.HasPrefix(text(d, `[data-testid=version]`), "v-test · ") {
		t.Errorf("footer = %q / %q", text(d, `[data-testid=backup]`), text(d, `[data-testid=version]`))
	}
	if _, err := e.deps.Backup.BackupNow(t.Context(), e.owner.ID); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/accounts")
	if text(d, `[data-testid=backup]`) != "Last backup: today 09:00" {
		t.Errorf("footer after a backup = %q", text(d, `[data-testid=backup]`))
	}
	d, _ = e.page("/settings/backup")
	if d.Find(`[data-testid=backup-item]`).Length() != 1 || !strings.Contains(text(d, `[data-testid=backup-item]`), "munshiji-20270310-090000.zip") {
		t.Errorf("recent = %q", text(d, `[data-testid=backup-item]`))
	}
	if d.Find(`input[name=keep]`).AttrOr("value", "") != "3" || !strings.HasSuffix(d.Find(`input[name=folder]`).AttrOr("value", ""), "backups") {
		t.Errorf("settings = %q %q", d.Find(`input[name=keep]`).AttrOr("value", ""), d.Find(`input[name=folder]`).AttrOr("value", ""))
	}
	// auto-backup settings
	folder := t.TempDir()
	if resp, _ := e.post("/settings/backup/auto", url.Values{"folder": {folder}, "keep": {"3"}}); resp.StatusCode != 303 {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	d, _ = e.page("/settings/backup")
	if d.Find(`input[name=folder]`).AttrOr("value", "") != folder || d.Find(`input[name=keep]`).AttrOr("value", "") != "3" {
		t.Error("settings not saved")
	}
	for name, f := range map[string]url.Values{"no folder": {"folder": {""}, "keep": {"3"}}, "keep 0": {"folder": {folder}, "keep": {"0"}}, "keep text": {"folder": {folder}, "keep": {"many"}}} {
		resp, body := e.post("/settings/backup/auto", f)
		if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=error]`).Length() != 1 {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
	// the export: both files, one profile or all
	resp, body = e.get("/settings/backup/export?from=2027-02&to=2027-02&profile=all")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "munshiji-export-2027-02-2027-02.zip") {
		t.Fatalf("export = %d %q", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	files = readZipBody(t, []byte(body))
	if !strings.Contains(files["transactions.csv"], "2027-02-28,Shubham,expense,HDFC Salary,,12000.00,INR") || !strings.Contains(files["checkin_flows.csv"], "figure,money_out,50000.00,INR") {
		t.Errorf("export contents:\n%s\n%s", files["transactions.csv"], files["checkin_flows.csv"])
	}
	_, body = e.get("/settings/backup/export?from=2027-02&to=2027-02&profile=" + string(e.priya.ID))
	if files = readZipBody(t, []byte(body)); strings.Contains(files["transactions.csv"], "Shubham") {
		t.Error("another profile's data in Priya's export")
	}
	for _, bad := range []string{"/settings/backup/export", "/settings/backup/export?from=soon&to=2027-02", "/settings/backup/export?from=2027-02&to=2027-02&profile=nope"} {
		if resp, _ := e.get(bad); resp.StatusCode < 400 {
			t.Errorf("GET %s = %d", bad, resp.StatusCode)
		}
	}
}

// upload posts the restore form: a file part (if file != nil) and the confirmation text.
func (e *env) restoreUpload(file []byte, confirm string) (*http.Response, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("confirm", confirm)
	if file != nil {
		fw, _ := mw.CreateFormFile("file", "backup.zip")
		fw.Write(file)
	}
	mw.Close()
	req, _ := http.NewRequest("POST", e.ts.URL+"/settings/backup/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return e.do(req)
}

func TestSettings_Restore(t *testing.T) {
	e := newSeeded(t)
	_, zipBody := e.get("/settings/backup/download")
	backupZip := []byte(zipBody)

	// refusals: nothing changes
	for name, c := range map[string]struct {
		file    []byte
		confirm string
		want    string
	}{
		"no confirmation": {backupZip, "restore", "Type RESTORE"},
		"no file":         {nil, "RESTORE", "Choose a backup file"},
		"not a zip":       {[]byte("hello"), "RESTORE", "Nothing was changed"},
		"no manifest":     {zipOf(t, map[string]string{"db.sqlite": "x"}), "RESTORE", "Nothing was changed"},
	} {
		resp, body := e.restoreUpload(c.file, c.confirm)
		if resp.StatusCode != 422 || !strings.Contains(text(doc(t, body), `[data-testid=restore-error]`), c.want) {
			t.Errorf("%s = %d %q", name, resp.StatusCode, text(doc(t, body), `[data-testid=restore-error]`))
		}
	}
	if resp, _ := e.get("/"); resp.StatusCode != 200 {
		t.Fatal("a refused restore signed us out")
	}
	newer := zipOf(t, map[string]string{"db.sqlite": "x", "manifest.json": `{"schema_version": 99, "sha256": "00"}`})
	if resp, body := e.restoreUpload(newer, "RESTORE"); resp.StatusCode != 422 || !strings.Contains(text(doc(t, body), `[data-testid=restore-error]`), "Nothing was changed") {
		t.Errorf("newer schema = %d", resp.StatusCode)
	}

	// change the data, then restore the backup: the change is undone, everyone is signed out
	e.post("/settings/profiles", url.Values{"name": {"Added after the backup"}})
	other := newAnon(e)
	other.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	resp, _ := e.restoreUpload(backupZip, "RESTORE")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("restore = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := e.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("the restoring browser stayed signed in")
	}
	if resp, _ := other.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("another browser stayed signed in")
	}
	e.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	d, _ := e.page("/settings/profiles")
	if strings.Contains(strings.Join(rowNames(d), ","), "Added after") {
		t.Error("the profile added after the backup survived the restore")
	}
	// the safety snapshot is listed with the backups (but is not "the last backup")
	d, _ = e.page("/settings/backup")
	var listed []string
	d.Find(`[data-testid=backup-item]`).Each(func(_ int, s *goquery.Selection) {
		listed = append(listed, strings.TrimSpace(s.Find("span").First().Text()))
	})
	if len(listed) != 1 || !strings.HasPrefix(listed[0], "munshiji-pre-restore-") {
		t.Errorf("recent backups after a restore = %v", listed)
	}
	if d, _ = e.page("/accounts"); text(d, `[data-testid=backup]`) != "Last backup: never" {
		t.Errorf("a safety snapshot counts as the last backup: %q", text(d, `[data-testid=backup]`))
	}
	if d, _ = e.page("/"); !strings.Contains(text(d, `[data-testid=kpi-money-in]`), "₹1.5 L") {
		t.Errorf("dashboard after the restore: %q", text(d, `[data-testid=kpi-money-in]`))
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	return buf.Bytes()
}

func TestSettings_Market(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/settings/market")
	txt := text(d, `[data-testid=market]`)
	for _, want := range []string{"India", "INR", "in.yaml", "version 20", "v-test"} {
		if !strings.Contains(txt, want) {
			t.Errorf("market %q lacks %q", txt, want)
		}
	}
}

var _ = cookiejar.New

// Explicit tells the phone layout whether the URL named a section (list vs section page).
func TestSettings_ExplicitSection(t *testing.T) {
	e := newSeeded(t)
	if d, _ := e.page("/settings"); d.Find(".setwrap.idx").Length() != 1 {
		t.Error("/settings should render the index")
	}
	if d, _ := e.page("/settings/profiles"); d.Find(".setwrap.sect").Length() != 1 {
		t.Error("/settings/profiles should render a section")
	}
}

// T-100.6, T-100.13: built-in kinds show a badge and no controls; the owner adds, edits, archives and deletes; the form shows errors.
func TestSettings_T100_Kinds(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/settings/kinds")
	rows := d.Find(`[data-testid=set-row]`)
	if rows.Length() != 36 || rows.Find(".pill:contains(Built-in)").Length() != 36 || rows.Find("button").Length() != 0 {
		t.Fatalf("rows = %d, badges = %d, buttons = %d", rows.Length(), rows.Find(".pill:contains(Built-in)").Length(), rows.Find("button").Length())
	}
	resp, body := e.post("/settings/kinds", url.Values{"name": {"savings account"}, "nature": {"asset"}, "class": {"cash"}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-name]`).Length() != 1 {
		t.Fatalf("clash = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/kinds", url.Values{"name": {"Crypto wallet"}, "nature": {"asset"}, "class": {"investment"}}); resp.StatusCode != 303 {
		t.Fatalf("add = %d", resp.StatusCode)
	}
	d, _ = e.page("/settings/kinds")
	row := d.Find(`[data-testid=set-row]:contains("Crypto wallet")`)
	if row.Find(".pill:contains(Built-in)").Length() != 0 || row.Find("button").Length() != 3 { // Edit, Archive, Delete
		t.Fatalf("user row buttons = %d", row.Find("button").Length())
	}
	editHref := row.Find("button.link").First().AttrOr("hx-get", "")
	drawer, _ := e.page(editHref)
	if drawer.Find(`select[disabled]`).Length() != 0 || drawer.Find(`select[name=nature]`).Length() != 1 {
		t.Error("unused kind: nature must be editable")
	}
	id := strings.TrimPrefix(editHref, "/settings/drawer?kind=kind&id=")
	if resp, _ := e.post("/settings/kinds/archive", url.Values{"id": {id}, "archived": {"1"}}); resp.StatusCode != 303 {
		t.Fatalf("archive = %d", resp.StatusCode)
	}
	if d, _ = e.page("/accounts"); strings.Contains(d.Text(), "Crypto wallet") {
		t.Error("archived kind offered in + Account")
	}
	if resp, _ := e.post("/settings/kinds/delete", url.Values{"id": {id}}); resp.StatusCode != 303 {
		t.Fatalf("delete = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/settings/kinds/delete", url.Values{"id": {"savings"}}); resp.StatusCode != http.StatusConflict {
		t.Errorf("delete built-in = %d", resp.StatusCode)
	}
}

// T-102.1: the sidebar account block and both menus (D-149).
func TestShell_AccountBlock(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts")
	blk := d.Find(`.side .foot [data-testid=account-block]`)
	if blk.Length() != 1 || !strings.Contains(blk.Text(), e.owner.Username) {
		t.Fatalf("account block = %q", blk.Text())
	}
	if blk.Find(`a[href="/settings/mylogin"]`).Length() != 1 || blk.Find(`form[action="/logout"][method=post]`).Length() != 1 {
		t.Error("account block menu lacks My login or Sign out")
	}
	av := d.Find(`.top [data-testid=avatar]`).Parent()
	if av.Find(`a[href="/settings/mylogin"]`).Length() != 1 || av.Find(`form[action="/logout"]`).Length() != 1 {
		t.Error("avatar menu lacks My login or Sign out")
	}
}
