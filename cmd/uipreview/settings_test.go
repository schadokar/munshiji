package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/version"
)

func settings(t *testing.T, e *env, path string, c *http.Cookie) *goquery.Document {
	t.Helper()
	return page(e, path, c)
}

func menuKeys(d *goquery.Document) string {
	var k []string
	d.Find(`[data-testid="set-menu"] a`).Each(func(_ int, a *goquery.Selection) { k = append(k, a.AttrOr("data-key", "")) })
	return strings.Join(k, ",")
}

func zipEntries(t *testing.T, res *http.Response) map[string]string {
	t.Helper()
	b, _ := io.ReadAll(res.Body)
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		r, _ := f.Open()
		c, _ := io.ReadAll(r)
		out[f.Name] = string(c)
	}
	return out
}

func TestSettingsMenuAndOwnerOnly(t *testing.T) { // S-01, S-03, UT-10.1
	e := newEnv(t, true)
	owner, member := signedIn(e, "shubham"), signedIn(e, "priya")
	d := settings(t, e, "/settings", owner)
	if got := menuKeys(d); got != "mylogin,profiles,tags,categories,kinds,logins,backup,market" {
		t.Errorf("owner menu %s", got)
	}
	if d.Find(`[data-testid="set-menu"] a.on`).AttrOr("data-key", "") != "profiles" {
		t.Error("Profiles should be the default section")
	}
	if got := menuKeys(settings(t, e, "/settings", member)); got != "mylogin,profiles,tags,categories,market" {
		t.Errorf("member menu %s", got)
	}
	for _, p := range []string{"/settings/backup", "/settings/logins", "/settings/kinds", "/settings/drawer?kind=kind", "/settings/backup/download", "/settings/backup/export?from=2026-10&to=2026-11"} {
		if res := e.do("GET", p, nil, member); res.StatusCode != 403 {
			t.Errorf("member GET %s: %d", p, res.StatusCode)
		}
		if res := e.do("GET", p, nil, owner); res.StatusCode != 200 {
			t.Errorf("owner GET %s: %d", p, res.StatusCode)
		}
	}
	for _, p := range []string{"/settings/backup/auto", "/settings/backup/restore", "/settings/kinds", "/settings/kinds/archive", "/settings/kinds/delete", "/settings/logins", "/settings/logins/reset", "/settings/logins/remove"} {
		if res := e.do("POST", p, url.Values{"username": {"x"}}, member); res.StatusCode != 403 {
			t.Errorf("member POST %s: %d", p, res.StatusCode)
		}
	}
	if e.do("GET", "/settings/nope", nil, owner).StatusCode != 404 {
		t.Error("unknown section should be 404")
	}
}

func TestFooterVersion(t *testing.T) { // UT-10.3, C-10
	e := newEnv(t, true)
	for _, p := range []string{"/", "/settings", "/accounts"} {
		if got := txt(page(e, p, signedIn(e, "shubham")).Find(`[data-testid="version"]`)); !strings.Contains(got, version.Version) || !strings.Contains(got, "·") {
			t.Errorf("%s footer version %q", p, got)
		}
	}
}

func TestMyLogin(t *testing.T) { // S-04, S-05
	e := newEnv(t, true)
	c1 := signedIn(e, "priya")
	c2 := signedIn(e, "priya") // a second browser
	post := func(v url.Values) *http.Response { return e.do("POST", "/settings/mylogin/password", v, c1) }

	for name, v := range map[string]url.Values{
		"wrong current": {"current": {"nope"}, "new": {"another-pass-1"}, "confirm": {"another-pass-1"}},
		"short":         {"current": {goodPass}, "new": {"short"}, "confirm": {"short"}},
		"mismatch":      {"current": {goodPass}, "new": {"another-pass-1"}, "confirm": {"another-pass-2"}},
	} {
		res := post(v)
		if res.StatusCode != 422 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
		if txt(doc(t, res).Find(`[data-testid="error"]`)) == "" {
			t.Errorf("%s: no error message", name)
		}
	}
	if login(e, "priya", goodPass).StatusCode != 303 {
		t.Error("a refused change must leave the password unchanged")
	}
	if got := txt(settings(t, e, "/settings/mylogin", c1).Find(`[data-testid="sessions"]`)); !strings.Contains(got, "browsers") {
		t.Errorf("sessions text %q", got)
	}

	res := post(url.Values{"current": {goodPass}, "new": {"another-pass-1"}, "confirm": {"another-pass-1"}, "signout_others": {"1"}})
	if res.StatusCode != 303 {
		t.Fatalf("change: %d", res.StatusCode)
	}
	if login(e, "priya", goodPass).StatusCode != 401 || login(e, "priya", "another-pass-1").StatusCode != 303 {
		t.Error("the new password should be the only one that works")
	}
	if e.do("GET", "/settings", nil, c2).StatusCode != 303 || e.do("GET", "/settings", nil, c1).StatusCode != 200 {
		t.Error("other sessions end, this one stays")
	}
	// the separate button
	c3 := signedIn2(e, "priya", "another-pass-1")
	if res := e.do("POST", "/settings/mylogin/signout-others", url.Values{}, c1); res.StatusCode != 303 {
		t.Fatalf("sign out others: %d", res.StatusCode)
	}
	if e.do("GET", "/settings", nil, c3).StatusCode != 303 || e.do("GET", "/settings", nil, c1).StatusCode != 200 {
		t.Error("sign out other sessions")
	}
}

func signedIn2(e *env, user, pass string) *http.Cookie {
	e.t.Helper()
	c := session(e.do("POST", "/login", url.Values{"username": {user}, "password": {pass}, "next": {"/"}}))
	if c == nil {
		e.t.Fatalf("login %s failed", user)
	}
	return c
}

func rowOf(d *goquery.Document, name string) *goquery.Selection {
	return d.Find(`[data-testid="set-row"]`).FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Find("b").First().Text()) == name
	})
}

func switcher(d *goquery.Document) string {
	var n []string
	d.Find(`[data-testid="scope-menu"] a`).Each(func(_ int, a *goquery.Selection) { n = append(n, strings.TrimSuffix(a.Text(), "✓")) })
	return strings.Join(n, ",")
}

func TestProfilesSettings(t *testing.T) { // S-06, S-07, S-08, UT-10.4
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := settings(t, e, "/settings/profiles", c)
	if got := txt(rowOf(d, "Self").Find("small")); got != "9 accounts · last check-in 30 Nov" {
		t.Errorf("Self meta %q", got)
	}
	if got := txt(rowOf(d, "Mom").Find("small")); got != "2 accounts · last check-in 31 Oct" {
		t.Errorf("Mom meta %q", got)
	}
	dad := rowOf(d, "Dad")
	if dad.Find(".pill.arch").Length() != 1 || !strings.Contains(txt(dad), "archived Mar 2026") || !strings.Contains(txt(dad.Find("button[type=submit]")), "Unarchive") {
		t.Errorf("archived row %q", txt(dad))
	}

	if res := e.do("POST", "/settings/profiles", url.Values{"name": {"Kid"}}, c); res.StatusCode != 303 || loc(res) != "/settings/profiles" {
		t.Fatalf("add: %d %q", res.StatusCode, loc(res))
	}
	d = settings(t, e, "/settings/profiles", c)
	if got := txt(rowOf(d, "Kid").Find("small")); got != "0 accounts · no check-in yet" || switcher(d) != "Household,Self,Spouse,Mom,Kid" {
		t.Errorf("Kid meta %q, switcher %s", got, switcher(d))
	}
	for name, v := range map[string]url.Values{"empty": {"name": {" "}}, "duplicate": {"name": {"kid"}}, "archived name is reserved": {"name": {"dad"}}} {
		res := e.do("POST", "/settings/profiles", v, c)
		if res.StatusCode != 422 || txt(doc(t, res).Find(`[data-testid="err-name"]`)) == "" {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	// rename keeps the id, so the scope and the data stay attached
	e.do("POST", "/settings/profiles", url.Values{"id": {"self"}, "name": {"Me"}}, c)
	if got := switcher(settings(t, e, "/settings/profiles", c)); got != "Household,Me,Spouse,Mom,Kid" {
		t.Errorf("after rename %s", got)
	}
	if got := txt(page(e, "/accounts", c, scopeCookie("self")).Find(`[data-testid="scope-current"]`)); !strings.Contains(got, "Me") {
		t.Errorf("scope cookie lost after rename: %q", got)
	}

	// archive: out of the switcher and the Household figures, data kept; unarchive brings it back
	e.do("POST", "/settings/profiles/archive", url.Values{"id": {"mom"}, "archived": {"1"}}, c)
	d = settings(t, e, "/settings/profiles", c)
	if strings.Contains(switcher(d), "Mom") || rowOf(d, "Mom").Find(".pill.arch").Length() != 1 || !strings.Contains(txt(rowOf(d, "Mom").Find("small")), "2 accounts") {
		t.Errorf("archived Mom: switcher %s", switcher(d))
	}
	if page(e, "/accounts", c).Find(`[data-id="sbi-fd"]`).Length() != 0 {
		t.Error("an archived profile's accounts are in the Household view")
	}
	e.do("POST", "/settings/profiles/archive", url.Values{"id": {"mom"}, "archived": {"0"}}, c)
	if !strings.Contains(switcher(settings(t, e, "/settings/profiles", c)), "Mom") || page(e, "/accounts", c).Find(`[data-id="sbi-fd"]`).Length() != 1 {
		t.Error("unarchive should restore Mom")
	}
}

func TestTagsSettings(t *testing.T) { // S-09
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := settings(t, e, "/settings/tags", c)
	if got := txt(rowOf(d, "salary account").Find("small")); got != "2 accounts" || txt(rowOf(d, "travel").Find("small")) != "1 account" {
		t.Errorf("counts %q", got)
	}
	e.do("POST", "/settings/tags", url.Values{"old": {"travel"}, "name": {"trips"}}, c)
	if got := txt(acctRow(page(e, "/accounts", c), "axis-bluechip").Find(".tg")); got != "trips" {
		t.Errorf("tag on the account: %q", got)
	}
	opts := func() string {
		var o []string
		drawer(t, e, "/accounts/drawer").Find(`select[name=tag] option`).Each(func(_ int, s *goquery.Selection) { o = append(o, s.Text()) })
		return strings.Join(o, ",")
	}
	if got := opts(); got != "—,salary account,trips,retirement,emergency" {
		t.Errorf("tag options %s", got)
	}
	e.do("POST", "/settings/tags", url.Values{"name": {"kids"}}, c)
	e.do("POST", "/settings/tags/archive", url.Values{"name": {"emergency"}, "archived": {"1"}}, c)
	if got := opts(); got != "—,salary account,trips,retirement,kids" {
		t.Errorf("after add + archive %s", got)
	}
	d = settings(t, e, "/settings/tags", c)
	if rowOf(d, "emergency").Find(".pill.arch").Length() != 1 || !strings.Contains(txt(rowOf(d, "emergency").Find("button[type=submit]")), "Unarchive") {
		t.Error("archived tag row")
	}
	if res := e.do("POST", "/settings/tags", url.Values{"name": {"TRIPS"}}, c); res.StatusCode != 422 {
		t.Errorf("duplicate tag: %d", res.StatusCode)
	}
}

func TestCategoriesSettings(t *testing.T) { // S-10, S-11
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := settings(t, e, "/settings/categories", c)
	if rowOf(d, "Rent").Length() != 1 || !strings.Contains(txt(rowOf(d, "Rent").Find("small")), "12 uses") || rowOf(d, "Gym").Find(".pill.arch").Length() != 1 || rowOf(d, "Salary").Length() != 0 {
		t.Error("expense list")
	}
	if rowOf(settings(t, e, "/settings/categories?type=income", c), "Salary").Length() != 1 {
		t.Error("income list")
	}
	// the new-check-in form needs a row to show its category select; add one expense row template via partial
	add := func(v url.Values) *http.Response { return e.do("POST", "/settings/categories", v, c) }
	if res := add(url.Values{"name": {"Pets"}, "type": {"expense"}}); res.StatusCode != 303 || loc(res) != "/settings/categories?type=expense" {
		t.Fatalf("add: %d %q", res.StatusCode, loc(res))
	}
	opts := func() string {
		var o []string
		d := page(e, "/checkins/ci-self-nov", c)
		d.Find(`select[name="exp.0.cat"] option`).Each(func(_ int, s *goquery.Selection) { o = append(o, s.Text()) })
		return strings.Join(o, ",")
	}
	if got := opts(); !strings.Contains(got, "Pets") {
		t.Errorf("Pets missing from the check-in categories: %s", got)
	}
	add(url.Values{"name": {"Bonus"}, "type": {"income"}})
	if strings.Contains(opts(), "Bonus") || rowOf(settings(t, e, "/settings/categories?type=income", c), "Bonus").Length() != 1 {
		t.Error("an income category must not be offered for expenses")
	}
	e.do("POST", "/settings/categories/archive", url.Values{"name": {"Dining out"}, "type": {"expense"}, "archived": {"1"}}, c)
	d = settings(t, e, "/settings/categories", c)
	if rowOf(d, "Dining out").Find(".pill.arch").Length() != 1 {
		t.Error("archived category not marked")
	}
	// the saved check-in still shows its old expense in Dining out (old data keeps it)
	if got := page(e, "/checkins/ci-self-nov", c).Find(`select[name="exp.3.cat"] option[selected]`).Text(); got != "Dining out" {
		t.Errorf("old expense lost its category: %q", got)
	}
	// but a new check-in cannot choose it
	if strings.Contains(catOptionsNew(t, e, c), "Dining out") {
		t.Error("archived category offered for new entries")
	}
	if res := add(url.Values{"name": {"rent"}, "type": {"expense"}}); res.StatusCode != 422 {
		t.Errorf("duplicate: %d", res.StatusCode)
	}
}

// catOptionsNew reads the category choices of an empty expense row (what "+ add expense" returns).
func catOptionsNew(t *testing.T, e *env, c *http.Cookie) string {
	var o []string
	page(e, "/checkins/rows/expense?profile=self&k=9", c).Find(`select[name$=".cat"] option`).Each(func(_ int, s *goquery.Selection) { o = append(o, s.Text()) })
	return strings.Join(o, ",")
}

func TestLoginsSettings(t *testing.T) { // S-12, S-13, S-14
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := settings(t, e, "/settings/logins", c)
	owner := rowOf(d, "shubham")
	if owner.Find(".pill.owner").Length() != 1 || owner.Find("button").Length() != 0 || !strings.Contains(txt(d.Find(`[data-testid="cli-note"]`)), "munshiji reset-password shubham") {
		t.Errorf("owner row %q", txt(owner))
	}
	pr := rowOf(d, "priya")
	if pr.Find(`button[data-testid="reset"]`).Length() != 1 || pr.Find(`button[data-testid="remove"]`).Length() != 1 {
		t.Error("member row needs reset and remove")
	}

	// add: the new login signs in and sees every profile
	if res := e.do("POST", "/settings/logins", url.Values{"username": {"Mom"}, "password": {"temporary-pass-1"}}, c); res.StatusCode != 303 || loc(res) != "/settings/logins" {
		t.Fatalf("add: %d %q", res.StatusCode, loc(res))
	}
	mc := signedIn2(e, "mom", "temporary-pass-1")
	if got := switcher(page(e, "/", mc)); got != "Household,Self,Spouse,Mom" {
		t.Errorf("new login sees %s", got)
	}
	for name, v := range map[string]url.Values{"short": {"username": {"dad2"}, "password": {"short"}}, "duplicate": {"username": {"priya"}, "password": {"temporary-pass-1"}},
		"bad name": {"username": {"a b"}, "password": {"temporary-pass-1"}}, "empty": {"username": {""}, "password": {"temporary-pass-1"}}} {
		res := e.do("POST", "/settings/logins", v, c)
		if res.StatusCode != 422 || txt(doc(t, res).Find(`[data-testid^="err-"]`)) == "" {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	// reset: the member's sessions end, the temporary password works
	pc := signedIn(e, "priya")
	if res := e.do("POST", "/settings/logins/reset", url.Values{"username": {"priya"}, "password": {"reset-pass-123"}}, c); res.StatusCode != 303 {
		t.Fatalf("reset: %d", res.StatusCode)
	}
	if e.do("GET", "/", nil, pc).StatusCode != 303 || login(e, "priya", goodPass).StatusCode != 401 || login(e, "priya", "reset-pass-123").StatusCode != 303 {
		t.Error("reset should end sessions and change the password")
	}
	if e.do("POST", "/settings/logins/reset", url.Values{"username": {"priya"}, "password": {"x"}}, c).StatusCode != 422 {
		t.Error("short temporary password")
	}
	// the owner can only be reset from the CLI, and cannot be removed here
	for _, p := range []string{"/settings/logins/reset", "/settings/logins/remove"} {
		if res := e.do("POST", p, url.Values{"username": {"shubham"}, "password": {"reset-pass-123"}}, c); res.StatusCode != 422 {
			t.Errorf("owner via %s: %d", p, res.StatusCode)
		}
	}
	// remove
	if res := e.do("POST", "/settings/logins/remove", url.Values{"username": {"priya"}}, c); res.StatusCode != 303 {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	if login(e, "priya", "reset-pass-123").StatusCode != 401 || rowOf(settings(t, e, "/settings/logins", c), "priya").Length() != 0 {
		t.Error("removed login still works or is listed")
	}
}

func upload(t *testing.T, e *env, c *http.Cookie, confirm string, file []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("confirm", confirm)
	if file != nil {
		fw, _ := mw.CreateFormFile("file", "backup.zip")
		fw.Write(file)
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/settings/backup/restore", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(c)
	rec := httptest.NewRecorder()
	e.app.handler().ServeHTTP(rec, req)
	return rec.Result()
}

func zipOf(files map[string]string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	return b.Bytes()
}

func TestBackupDownloadAndAuto(t *testing.T) { // S-15, S-16
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	res := e.do("GET", "/settings/backup/download", nil, c)
	if res.Header.Get("Content-Type") != "application/zip" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), `attachment; filename="munshiji-20261208`) {
		t.Errorf("headers %q %q", res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"))
	}
	files := zipEntries(t, res)
	var m struct {
		AppVersion    string `json:"app_version"`
		SchemaVersion int    `json:"schema_version"`
		CreatedAt     string `json:"created_at"`
	}
	if _, ok := files["db.sqlite"]; !ok {
		t.Error("no database snapshot")
	}
	if _, ok := files["overlay.yaml"]; ok {
		t.Error("overlay file in the backup")
	}
	if err := json.Unmarshal([]byte(files["manifest.json"]), &m); err != nil || m.AppVersion != version.Version || m.SchemaVersion != 1 || !strings.HasPrefix(m.CreatedAt, "2026-12-08") {
		t.Errorf("manifest %+v %v", m, err)
	}

	d := settings(t, e, "/settings/backup", c)
	if d.Find(`input[name=folder]`).AttrOr("value", "") == "" || d.Find(`input[name=keep]`).AttrOr("value", "") != "3" || d.Find(`[data-testid="backup-item"]`).Length() != 4 {
		t.Error("auto-backup settings")
	}
	if res := e.do("POST", "/settings/backup/auto", url.Values{"folder": {"/Users/me/Drive/munshiji"}, "keep": {"2"}}, c); res.StatusCode != 303 || loc(res) != "/settings/backup" {
		t.Fatalf("save: %d %q", res.StatusCode, loc(res))
	}
	d = settings(t, e, "/settings/backup", c)
	if d.Find(`input[name=folder]`).AttrOr("value", "") != "/Users/me/Drive/munshiji" || d.Find(`input[name=keep]`).AttrOr("value", "") != "2" || d.Find(`[data-testid="backup-item"]`).Length() != 2 {
		t.Errorf("saved: %q, %d kept", d.Find(`input[name=folder]`).AttrOr("value", ""), d.Find(`[data-testid="backup-item"]`).Length())
	}
	for name, v := range map[string]url.Values{"keep 0": {"folder": {"/x"}, "keep": {"0"}}, "keep text": {"folder": {"/x"}, "keep": {"many"}}, "no folder": {"folder": {""}, "keep": {"3"}}} {
		res := e.do("POST", "/settings/backup/auto", v, c)
		if res.StatusCode != 422 || txt(doc(t, res).Find(`[data-testid="error"]`)) == "" {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

func TestRestore(t *testing.T) { // UT-10.2, S-17 (server side), S-19
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := settings(t, e, "/settings/backup", c)
	btn := d.Find(`button[data-testid="restore"]`)
	if _, off := btn.Attr("disabled"); !off || d.Find(`input[name=confirm][data-confirm="RESTORE"]`).Length() != 1 {
		t.Error("Restore must start disabled with the typed-confirmation input")
	}
	good := zipOf(map[string]string{"db.sqlite": "x", "manifest.json": `{"app_version":"v0.9","schema_version":1,"created_at":"2026-12-01T10:00:00Z"}`})
	for name, tc := range map[string]struct {
		confirm string
		file    []byte
		msg     string
	}{
		"no confirmation": {"", good, "RESTORE"},
		"wrong text":      {"restore", good, "RESTORE"},
		"no file":         {"RESTORE", nil, "file"},
		"not a zip":       {"RESTORE", []byte("hello"), "backup"},
		"no manifest":     {"RESTORE", zipOf(map[string]string{"db.sqlite": "x"}), "manifest"},
		"newer schema":    {"RESTORE", zipOf(map[string]string{"manifest.json": `{"app_version":"v9","schema_version":99}`}), "newer"},
	} {
		res := upload(t, e, c, tc.confirm, tc.file)
		if res.StatusCode != 422 || !strings.Contains(txt(doc(t, res).Find(`[data-testid="restore-error"]`)), tc.msg) {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
		if e.do("GET", "/settings", nil, c).StatusCode != 200 {
			t.Fatalf("%s: a refused restore must leave the session and data alone", name)
		}
	}
	res := upload(t, e, c, "RESTORE", good)
	if res.StatusCode != 303 || loc(res) != "/login" {
		t.Fatalf("restore: %d %q", res.StatusCode, loc(res))
	}
	if e.do("GET", "/settings", nil, c).StatusCode != 303 {
		t.Error("restore signs everyone out")
	}
	d = settings(t, e, "/settings/backup", signedIn(e, "shubham"))
	if !strings.Contains(txt(d.Find(`[data-testid="backup-item"]`).First()), "pre-restore") {
		t.Errorf("pre-restore snapshot missing: %q", txt(d.Find(`[data-testid="backup-item"]`).First()))
	}
}

func TestExportCSV(t *testing.T) { // D-019
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	get := func(q string) map[string]string {
		res := e.do("GET", "/settings/backup/export?"+q, nil, c)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/zip" || !strings.Contains(res.Header.Get("Content-Disposition"), "munshiji-export") {
			t.Fatalf("%s: %d %q", q, res.StatusCode, res.Header.Get("Content-Type"))
		}
		return zipEntries(t, res)
	}
	f := get("from=2026-10&to=2026-11&profile=self")
	tx := f["transactions.csv"]
	if !strings.HasPrefix(tx, "date,profile,kind,category,account,note,amount\n") || !strings.Contains(tx, "2026-11-30,Self,expense,Rent,HDFC Savings,Nov rent,35000.00") ||
		!strings.Contains(tx, "2026-10-31,Self,withdrawal,,SBI FD 2026 → HDFC Savings,FD matured,150000.00") || strings.Contains(tx, "Spouse") || strings.Contains(tx, "2026-09") {
		t.Errorf("transactions.csv:\n%s", tx)
	}
	if _, ok := f["checkin_flows.csv"]; !ok {
		t.Error("no checkin_flows.csv")
	}
	if all := get("from=2026-10&to=2026-11&profile=all")["transactions.csv"]; !strings.Contains(all, "Spouse") || strings.Contains(all, "Dad") {
		t.Error("all profiles means every active profile")
	}
	if empty := get("from=2026-12&to=2026-12&profile=all")["transactions.csv"]; strings.Count(empty, "\n") != 1 {
		t.Errorf("empty range:\n%s", empty)
	}
	if e.do("GET", "/settings/backup/export?from=nope&to=2026-11", nil, c).StatusCode != 400 {
		t.Error("bad month should be 400")
	}
}

func TestSettingsDrawers(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := drawerAs(t, e, c, "/settings/drawer?kind=profile")
	if d.Find(`form[hx-post="/settings/profiles"] input[name=name]`).Length() != 1 || !strings.Contains(d.Find("h2").First().Text(), "Add profile") {
		t.Error("profile drawer")
	}
	d = drawerAs(t, e, c, "/settings/drawer?kind=profile&id=self")
	if d.Find(`input[name=name]`).AttrOr("value", "") != "Self" || d.Find(`input[type=hidden][name=id]`).AttrOr("value", "") != "self" || !strings.Contains(d.Find("h2").First().Text(), "Edit") {
		t.Error("edit profile drawer")
	}
	if drawerAs(t, e, c, "/settings/drawer?kind=category").Find(`select[name=type] option`).Length() != 2 {
		t.Error("category drawer needs a type")
	}
	d = drawerAs(t, e, c, "/settings/drawer?kind=login")
	if d.Find(`input[name=username]`).Length() != 1 || d.Find(`input[type=password][name=password]`).Length() != 1 {
		t.Error("login drawer")
	}
	d = drawerAs(t, e, c, "/settings/drawer?kind=reset&username=priya")
	if d.Find(`input[type=hidden][name=username]`).AttrOr("value", "") != "priya" || d.Find(`form[hx-post="/settings/logins/reset"]`).Length() != 1 {
		t.Error("reset drawer")
	}
	// X-14: an error comes back in the drawer with the typed value
	res := e.do("POST", "/settings/profiles", url.Values{"name": {"spouse"}}, c)
	dd := doc(t, res)
	if res.StatusCode != 422 || dd.Find(`input[name=name]`).AttrOr("value", "") != "spouse" || txt(dd.Find(`[data-testid="err-name"]`)) == "" {
		t.Error("error should re-render the drawer with the value")
	}
	if got := e.do("GET", "/settings/drawer?kind=nope", nil, c).StatusCode; got != 404 {
		t.Errorf("unknown drawer kind: %d", got)
	}
	if got := e.do("GET", "/settings/drawer?kind=login", nil, signedIn(e, "priya")).StatusCode; got != 403 {
		t.Errorf("member login drawer: %d", got)
	}
}

func drawerAs(t *testing.T, e *env, c *http.Cookie, path string) *goquery.Document {
	t.Helper()
	return page(e, path, c)
}

func TestMarketSettings(t *testing.T) {
	e := newEnv(t, true)
	snap, _ := catalogue.Embedded{}.Snapshot()
	d := settings(t, e, "/settings/market", signedIn(e, "priya")) // members see it too
	all := txt(d.Find(`[data-testid="market"]`))
	for _, want := range []string{"India", "INR", "in.yaml", snap.Version, version.Version} {
		if !strings.Contains(all, want) {
			t.Errorf("market page lacks %q: %q", want, all)
		}
	}
}

// T-100.6/7: built-in kinds have a badge and no controls; a used kind's drawer locks nature, class and asset class.
func TestSettingsAccountKinds(t *testing.T) {
	e := newEnv(t, true)
	owner := signedIn(e, "shubham")
	d := settings(t, e, "/settings/kinds", owner)
	builtin := d.Find(`[data-testid=set-row]:has(.pill:contains("Built-in"))`)
	if builtin.Length() != 5 || builtin.Find("button").Length() != 0 {
		t.Errorf("built-in rows = %d, buttons = %d", builtin.Length(), builtin.Find("button").Length())
	}
	if d.Find(`[data-testid=set-row]:contains("Bullion") button`).Length() != 3 || d.Find(`[data-testid=set-row]:contains("Crypto wallet") button`).Length() != 2 {
		t.Error("unused kind wants Edit, Archive, Delete; a used one only Edit and Archive")
	}
	if dr := settings(t, e, "/settings/drawer?kind=kind&label=Crypto+wallet", owner); dr.Find(`select[disabled]`).Length() != 3 || dr.Find(`[data-testid=kind-locked]`).Length() != 1 {
		t.Error("used kind: fields must be disabled with a reason")
	}
	if dr := settings(t, e, "/settings/drawer?kind=kind&label=Bullion", owner); dr.Find(`select[disabled]`).Length() != 0 {
		t.Error("unused kind: fields must be editable")
	}
	if res := e.do("POST", "/settings/kinds", url.Values{"name": {"A"}, "nature": {"liability"}, "class": {"investment"}}, owner); res.StatusCode != 422 {
		t.Errorf("liability investment = %d", res.StatusCode)
	}
}
