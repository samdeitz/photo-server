package main

import (
	"database/sql"
	"encoding/json"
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

type CheckRequest struct {
	SHA256 []string `json:"sha256"`
}

type CheckResponse struct {
	Missing []string `json:"missing"`
}

func handleCheck(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CheckRequest
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		missing := []string{}
		for _, fingerprint := range req.SHA256 {
			var exists bool
			if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM photos WHERE sha256 = ?)`, fingerprint).Scan(&exists); err != nil {
				log.Println(err)
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			if !exists {
				missing = append(missing, fingerprint)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(CheckResponse{Missing: missing})
	}
}

func main() {
	db, err := openDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", handleStatus(db))
	mux.HandleFunc("POST /v1/photos/check", handleCheck(db))

	fmt.Print("Server Started...\n")
	fmt.Print("Listening on 127.0.0.1:8091\n")

	log.Fatal(http.ListenAndServe("127.0.0.1:8091", mux))
}
