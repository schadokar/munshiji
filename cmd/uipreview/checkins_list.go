package main

import "net/http"

// checkinsRedirect keeps the old list URL working (D-122).
func (a *app) checkinsRedirect(w http.ResponseWriter, r *http.Request, user string) {
	http.Redirect(w, r, "/accounts?tab=history", http.StatusSeeOther)
}
