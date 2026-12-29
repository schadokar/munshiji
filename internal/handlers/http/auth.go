package handlers

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/auth"
)

type authPage struct {
	Step                  int
	Username, Next, Error string
	Folder, Notice, Moved string // Folder: the data folder field, "" hides it; Moved: where the data went
	Pick                  bool   // a folder dialog is available
}

const sessionMaxAge = 7 * 24 * 3600 // the idle limit; the server enforces it too

func (s *Server) canPick() bool { return s.FolderPicker != nil && s.FolderPicker.Available() }

// folderField is the data folder shown at setup: the current one, or what step 1 sent on. "" when it can't be changed.
func (s *Server) folderField(r *http.Request) string {
	if s.DataFolder == nil || s.DataFolder.Locked() {
		return ""
	}
	if f := strings.TrimSpace(r.FormValue("folder")); f != "" {
		return f
	}
	return s.DataFolder.Path()
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if ok, err := s.Auth.IsSetUp(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		step := 1
		if r.URL.Query().Get("step") == "2" {
			step = 2
		}
		s.fail2(w, r, s.render(w, http.StatusOK, "setup.html", authPage{Step: step, Folder: s.folderField(r), Pick: s.canPick()}))
		return
	}
	user, pass := strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	msg := ""
	if user == "" || pass == "" || r.FormValue("confirm") == "" { // the form is novalidate: blanks are caught here
		msg = "Fill in all three fields"
	} else if pass != r.FormValue("confirm") {
		msg = "Passwords do not match"
	}
	folder := s.folderField(r)
	if msg == "" && folder != "" && filepath.Clean(folder) != s.DataFolder.Path() {
		before := s.DataFolder.Path()
		setUp, err := s.DataFolder.Adopt(r.Context(), folder)
		switch {
		case errors.Is(err, models.ErrInvalid): // back to step 1, where the field is editable
			s.fail2(w, r, s.render(w, http.StatusUnprocessableEntity, "setup.html", authPage{Step: 1, Folder: folder, Pick: s.canPick(), Error: cleanMessage(err)}))
			return
		case err != nil:
			s.fail(w, r, err)
			return
		case setUp:
			http.Redirect(w, r, "/login?found=1", http.StatusSeeOther)
			return
		case s.DataFolder.Path() != before:
			// This server still holds the old app. 307 repeats the same POST, which the host now
			// hands to the new one; Adopt there finds it already in that folder and setup runs.
			http.Redirect(w, r, "/setup", http.StatusTemporaryRedirect)
			return
		}
	}
	if msg == "" {
		_, err := s.Auth.Setup(r.Context(), user, pass)
		switch {
		case errors.Is(err, models.ErrConflict): // set up in the meantime
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		case errors.Is(err, models.ErrInvalid):
			msg = cleanMessage(err)
		case err != nil:
			s.fail(w, r, err)
			return
		}
	}
	if msg != "" {
		s.fail2(w, r, s.render(w, http.StatusUnprocessableEntity, "setup.html", authPage{Step: 2, Username: user, Error: msg, Folder: folder}))
		return
	}
	// The household needs a first profile before any check-in; it takes the owner's name and can be renamed in Settings.
	if _, err := s.Household.CreateProfile(r.Context(), titleCase(strings.ToLower(user))); err != nil {
		s.fail(w, r, err)
		return
	}
	s.signIn(w, r, user, pass, "/")
}

// titleCase turns "shubham.k" into "Shubham.k": enough for a first profile name.
func titleCase(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// signIn logs in with the given credentials, sets the cookie and redirects.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request, user, pass, next string) {
	token, _, err := s.Auth.Login(r.Context(), user, pass)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setCookie(w, r, sessionCookie, token, sessionMaxAge)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if ok, err := s.Auth.IsSetUp(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if !ok {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	next := safeNext(r.FormValue("next"))
	if r.Method == http.MethodGet {
		page := authPage{Next: next}
		switch {
		case r.URL.Query().Get("found") == "1":
			page.Notice = "Found munshiji data here, sign in"
		case r.URL.Query().Get("moved") == "1" && s.DataFolder != nil:
			page.Moved = s.DataFolder.Path()
		}
		s.fail2(w, r, s.render(w, http.StatusOK, "login.html", page))
		return
	}
	user := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	page := authPage{Username: user, Next: next}
	if user == "" || r.FormValue("password") == "" { // the form is novalidate; a blank is not a failed attempt
		page.Error = "Enter your username and password"
		s.fail2(w, r, s.render(w, http.StatusUnprocessableEntity, "login.html", page))
		return
	}
	token, _, err := s.Auth.Login(r.Context(), user, r.FormValue("password"))
	switch {
	case err == nil:
		s.setCookie(w, r, sessionCookie, token, sessionMaxAge)
		s.setCookie(w, r, scopeCookie, "", -1) // a new sign-in starts on the login's own profile (D-062)
		http.Redirect(w, r, next, http.StatusSeeOther)
	case errors.Is(err, auth.ErrTooManyAttempts):
		page.Error = "Too many attempts, try again in a minute"
		s.fail2(w, r, s.render(w, http.StatusTooManyRequests, "login.html", page))
	case errors.Is(err, auth.ErrBadCredentials):
		page.Error = "Username or password is wrong"
		s.fail2(w, r, s.render(w, http.StatusUnauthorized, "login.html", page))
	default:
		s.fail(w, r, err)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	s.Auth.Logout(r.Context(), c.Token)
	s.setCookie(w, r, sessionCookie, "", -1)
	s.setCookie(w, r, scopeCookie, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
	return nil
}

// setScope stores the Scope (a profile ID or "household") and returns to the page.
func (s *Server) setScope(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	to := "household"
	for _, p := range c.Profiles {
		if string(p.ID) == r.FormValue("to") {
			to = string(p.ID)
		}
	}
	s.setCookie(w, r, scopeCookie, to, 0)
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
	return nil
}

// fail2 reports a render error (a template bug) for handlers outside the guarded wrapper.
func (s *Server) fail2(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		s.fail(w, r, err)
	}
}
