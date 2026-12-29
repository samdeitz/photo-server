package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
)

func handleStatus(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var count int
		err := db.QueryRow(`
				SELECT COUNT(*) FROM photos
			`).Scan(&count)
		if err != nil {
			log.Println(err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"photos": %d}`+"\n", count)
	}
}
