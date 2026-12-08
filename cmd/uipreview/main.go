// Command uipreview serves the UI from dummy data on 127.0.0.1:7071. Not part of the product binary.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/web"
)

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(web.FS))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		data := map[string]any{
			"NetWorth":    int64(123456700),
			"SavingsRate": 8.5,
			"AsOf":        time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC),
			"Rows": []struct {
				Name  string
				Paise int64
			}{{"HDFC Salary", 29000000}, {"FD1", 10000000}, {"Lent to Ramesh", 0}},
		}
		if err := view.Render(w, web.FS, "home.html", data); err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	return mux
}

func main() {
	addr := "127.0.0.1:7071"
	log.Println("uipreview on http://" + addr)
	log.Fatal(http.ListenAndServe(addr, newHandler()))
}
