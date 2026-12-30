package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
)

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

		if len(req.SHA256) > 500 {
			http.Error(w, "too many fingerprints", http.StatusBadRequest)
			return
		}

		missing := []string{}
		for _, fingerprint := range req.SHA256 {
			if !validSHA256(fingerprint) {
				log.Println("Invalid SHA256 fingerprint requested")
				http.Error(w, "Invalid SHA256", http.StatusBadRequest)
				return
			}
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
