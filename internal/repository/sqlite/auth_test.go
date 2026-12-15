package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/auth"
)

type fakePack struct{}

func (fakePack) Pack() models.Pack {
	return models.Pack{Market: "in", BaseCurrency: "INR", Categories: []models.Category{
		{Name: "Salary", Type: "income"}, {Name: "Interest", Type: "income"}, {Name: "Rent", Type: "expense"},
	}, Tags: []string{"Salary", "Travel"}}
}

type fakeImporter struct{ calls int }

func (f *fakeImporter) Import(context.Context) error { f.calls++; return nil }

type authEnv struct {
	svc *auth.Service
	db  *sql.DB
	clk *clock.Fake
	imp *fakeImporter
}

const pw = "correct-horse-1"

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clk := clock.NewFake(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC))
	imp := &fakeImporter{}
	return &authEnv{auth.New(NewAuthStore(db), clk, fakePack{}, imp), db, clk, imp}
}

// setup creates the owner "sir" and returns their ID.
func (e *authEnv) setup(t *testing.T) models.Login {
	t.Helper()
	l, err := e.svc.Setup(context.Background(), "sir", pw)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (e *authEnv) member(t *testing.T, owner models.Login, name string) models.Login {
	t.Helper()
	l, err := e.svc.AddLogin(context.Background(), owner.ID, name, pw)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (e *authEnv) login(t *testing.T, user, password string) string {
	t.Helper()
	tok, _, err := e.svc.Login(context.Background(), user, password)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (e *authEnv) valid(token string) bool {
	_, err := e.svc.Validate(context.Background(), token)
	return err == nil
}

func (e *authEnv) count(t *testing.T, query string, args ...any) (n int) {
	t.Helper()
	if err := e.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSetup_T3_01(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	if !owner.IsOwner || owner.Username != "sir" {
		t.Fatalf("owner = %+v", owner)
	}
	if n := e.count(t, `SELECT count(*) FROM household WHERE market='in' AND base_currency='INR'`); n != 1 {
		t.Fatal("household row missing")
	}
	if n := e.count(t, `SELECT count(*) FROM logins WHERE is_owner = 1`); n != 1 {
		t.Fatal("owner login missing")
	}
	if n := e.count(t, `SELECT count(*) FROM categories`); n != 3 {
		t.Fatalf("categories = %d", n)
	}
	if e.imp.calls != 1 {
		t.Fatalf("catalogue import calls = %d", e.imp.calls)
	}
}

func TestSetup_T3_02_Twice(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	_, err := e.svc.Setup(context.Background(), "other", pw)
	if !errors.Is(err, models.ErrConflict) || !strings.Contains(err.Error(), "already set up") {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM logins`); n != 1 {
		t.Fatalf("logins = %d", n)
	}
}

func TestOwnerIndex_T3_03(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	_, err := e.db.Exec(`INSERT INTO logins (id, username, password_hash, is_owner, created_at, updated_at) VALUES ('x','second','h',1,'t','t')`)
	if err == nil {
		t.Fatal("second owner accepted by the DB")
	}
}

func TestPasswordStored_T3_04(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	var h string
	e.db.QueryRow(`SELECT password_hash FROM logins`).Scan(&h)
	if !strings.HasPrefix(h, "$argon2id$") || strings.Contains(h, pw) {
		t.Fatalf("hash = %s", h)
	}
}

func TestLogin_T3_05_TokenHashStored(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	tok := e.login(t, "sir", pw)
	sum := sha256.Sum256([]byte(tok))
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE token_hash = ?`, hex.EncodeToString(sum[:])); n != 1 {
		t.Fatal("sha256 of the token not stored")
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE token_hash = ?`, tok); n != 0 {
		t.Fatal("raw token stored")
	}
	if len(tok) != 43 { // 32 bytes, base64url without padding
		t.Fatalf("token length = %d", len(tok))
	}
	if _, _, err := e.svc.Login(context.Background(), "sir", "wrong-horse-1"); !errors.Is(err, auth.ErrBadCredentials) {
		t.Fatalf("wrong password err = %v", err)
	}
	if _, _, err := e.svc.Login(context.Background(), "nobody", pw); !errors.Is(err, auth.ErrBadCredentials) {
		t.Fatalf("unknown user err = %v", err)
	}
}

func TestLogin_T3_06_T3_07_RateLimit(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	e.member(t, owner, "maya")
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		e.svc.Login(ctx, "sir", "wrong-horse-1")
	}
	if _, _, err := e.svc.Login(ctx, "sir", pw); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("6th attempt err = %v", err)
	}
	if _, _, err := e.svc.Login(ctx, "maya", pw); err != nil {
		t.Fatalf("other username blocked: %v", err)
	}
	e.clk.Advance(time.Minute)
	if _, _, err := e.svc.Login(ctx, "sir", pw); err != nil {
		t.Fatalf("after a minute: %v", err)
	}
}

func TestValidate_T3_08_IdleExpiry(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	ctx := context.Background()
	lastSeen := func(tok string) string {
		sum := sha256.Sum256([]byte(tok))
		var s string
		e.db.QueryRow(`SELECT last_seen_at FROM sessions WHERE token_hash = ?`, hex.EncodeToString(sum[:])).Scan(&s)
		return s
	}

	tok := e.login(t, "sir", pw)
	e.clk.Advance(7*24*time.Hour - time.Second)
	if _, err := e.svc.Validate(ctx, tok); err != nil {
		t.Fatalf("just inside 7 days: %v", err)
	}
	if got, want := lastSeen(tok), e.clk.Now().UTC().Format(time.RFC3339); got != want {
		t.Fatalf("last_seen_at = %s, want %s", got, want)
	}

	// refreshed at most once a minute
	before := lastSeen(tok)
	e.clk.Advance(10 * time.Second)
	e.svc.Validate(ctx, tok)
	if lastSeen(tok) != before {
		t.Fatal("last_seen_at written twice within a minute")
	}

	tok2 := e.login(t, "sir", pw)
	e.clk.Advance(7*24*time.Hour + time.Second)
	if _, err := e.svc.Validate(ctx, tok2); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expired session err = %v", err)
	}
	if _, err := e.svc.Validate(ctx, "garbage"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("unknown token err = %v", err)
	}
}

func TestAddLogin_T3_09(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	ctx := context.Background()
	l, err := e.svc.AddLogin(ctx, owner.ID, "  Maya ", pw)
	if err != nil || l.Username != "maya" || l.IsOwner {
		t.Fatalf("login = %+v, %v", l, err)
	}
	if _, err := e.svc.AddLogin(ctx, owner.ID, "MAYA", pw); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := e.svc.AddLogin(ctx, owner.ID, "ok-name", "short"); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("short password err = %v", err)
	}
	if _, err := e.svc.AddLogin(ctx, owner.ID, "no spaces", pw); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("bad username err = %v", err)
	}
}

func TestMemberForbidden_T3_10(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	maya := e.member(t, owner, "maya")
	raj := e.member(t, owner, "raj")
	ctx := context.Background()
	if _, err := e.svc.AddLogin(ctx, maya.ID, "third", pw); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("add: %v", err)
	}
	if err := e.svc.ResetPassword(ctx, maya.ID, raj.ID, "new-password-1"); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("reset: %v", err)
	}
	if err := e.svc.RemoveLogin(ctx, maya.ID, raj.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("remove: %v", err)
	}
}

func TestChangePassword_T3_11(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	ctx := context.Background()
	current, other := e.login(t, "sir", pw), e.login(t, "sir", pw)

	if err := e.svc.ChangePassword(ctx, owner.ID, current, "wrong-horse-1", "new-password-1"); !errors.Is(err, auth.ErrBadCredentials) {
		t.Fatalf("wrong current: %v", err)
	}
	if !e.valid(other) {
		t.Fatal("failed change revoked a session")
	}
	if err := e.svc.ChangePassword(ctx, owner.ID, current, pw, "new-password-1"); err != nil {
		t.Fatal(err)
	}
	if !e.valid(current) || e.valid(other) {
		t.Fatal("current kept and other revoked expected")
	}
	if _, _, err := e.svc.Login(ctx, "sir", pw); err == nil {
		t.Fatal("old password still works")
	}
	e.login(t, "sir", "new-password-1")
}

func TestOwnerReset_T3_12(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	maya := e.member(t, owner, "maya")
	ctx := context.Background()
	tok1, tok2 := e.login(t, "maya", pw), e.login(t, "maya", pw)
	ownerTok := e.login(t, "sir", pw)

	if err := e.svc.ResetPassword(ctx, owner.ID, maya.ID, "new-password-1"); err != nil {
		t.Fatal(err)
	}
	if e.valid(tok1) || e.valid(tok2) {
		t.Fatal("member sessions survived the reset")
	}
	if !e.valid(ownerTok) {
		t.Fatal("owner session revoked")
	}
	e.login(t, "maya", "new-password-1")
}

func TestRemoveLogin(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.setup(t)
	maya := e.member(t, owner, "maya")
	ctx := context.Background()
	tok := e.login(t, "maya", pw)
	if err := e.svc.RemoveLogin(ctx, owner.ID, owner.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("remove self: %v", err)
	}
	if err := e.svc.RemoveLogin(ctx, owner.ID, maya.ID); err != nil {
		t.Fatal(err)
	}
	if e.valid(tok) {
		t.Fatal("removed login's session still valid")
	}
	if _, _, err := e.svc.Login(ctx, "maya", pw); !errors.Is(err, auth.ErrBadCredentials) {
		t.Fatalf("login after removal: %v", err)
	}
}

func TestResetByUsername_T3_13(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	ctx := context.Background()
	tok := e.login(t, "sir", pw)
	if err := e.svc.ResetPasswordByUsername(ctx, "Sir", "new-password-1"); err != nil {
		t.Fatal(err)
	}
	if e.valid(tok) {
		t.Fatal("old session survived")
	}
	e.login(t, "sir", "new-password-1")
	if err := e.svc.ResetPasswordByUsername(ctx, "nobody", "new-password-1"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown login: %v", err)
	}
}

func TestLogout(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	tok := e.login(t, "sir", pw)
	e.svc.Logout(context.Background(), tok)
	if e.valid(tok) {
		t.Fatal("session valid after logout")
	}
}

func TestLogin_ConcurrentGuessesAreLimited(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	bad, blocked := 0, 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := e.svc.Login(context.Background(), "sir", "wrong-horse-1")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, auth.ErrBadCredentials):
				bad++
			case errors.Is(err, auth.ErrTooManyAttempts):
				blocked++
			}
		}()
	}
	wg.Wait()
	if bad > 5 || blocked < 15 {
		t.Fatalf("verified %d guesses, blocked %d; want at most 5 and at least 15", bad, blocked)
	}
}

func TestTags_T35_02_SetupSeeds(t *testing.T) {
	e := newAuthEnv(t)
	e.setup(t)
	if n := e.count(t, `SELECT count(*) FROM tags`); n != 2 {
		t.Fatalf("tags = %d", n)
	}
}

func TestTags_T35_03_04_Backfill(t *testing.T) {
	e := newAuthEnv(t)
	ctx, ts := context.Background(), NewTagStore(e.db)
	names := []string{"Salary", "Travel", "Home"}
	exec := func(q string) {
		t.Helper()
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// empty table gains all, a second run adds nothing
	for i, want := range []int{3, 3} {
		if err := ts.EnsureTags(ctx, names, e.clk.Now()); err != nil {
			t.Fatal(err)
		}
		if n := e.count(t, `SELECT count(*) FROM tags`); n != want {
			t.Fatalf("run %d: tags = %d", i, n)
		}
	}
	// user tag, archived pack tag and a lowercase twin all survive
	exec(`DELETE FROM tags`)
	exec(`INSERT INTO tags(id,name,archived_at,created_at,updated_at) VALUES ('a','Holiday',NULL,'x','x'),('b','Travel','2026-01-01','x','x'),('c','salary',NULL,'x','x')`)
	if err := ts.EnsureTags(ctx, names, e.clk.Now()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM tags`); n != 4 { // Holiday, Travel, salary + Home
		t.Fatalf("tags = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM tags WHERE name='Travel' AND archived_at IS NOT NULL`); n != 1 {
		t.Fatal("Travel was changed")
	}
	if n := e.count(t, `SELECT count(*) FROM tags WHERE lower(name)='salary'`); n != 1 {
		t.Fatal("second Salary added")
	}
}
