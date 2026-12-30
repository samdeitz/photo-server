package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type CreateRequest struct {
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	OriginalName string `json:"original_name"`
}

type CreateResponse struct {
	ID string `json:"id"`
}

func handleCreateUpload(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateRequest
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			log.Println(err)
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}

		if req.Size <= 0 || req.Size > 200<<20 {
			log.Println("Invalid file size, must be between 0 and 200MB")
			http.Error(w, "Invalid file size, must be between 0 and 200MB", http.StatusBadRequest)
			return
		}
		if !validSHA256(req.SHA256) {
			log.Println("Invalid SHA256")
			http.Error(w, "Invalid SHA256", http.StatusBadRequest)
			return
		}
		if req.OriginalName == "" {
			log.Println("Missing original name")
			http.Error(w, "missing original name", http.StatusBadRequest)
			return
		}

		id := rand.Text()
		_, err := db.Exec(`INSERT INTO uploads 
		(id, sha256, size, original_name, updated_at) 
		VALUES (?, ?, ?, ?, ?)`,
			id, req.SHA256, req.Size, req.OriginalName, time.Now().Unix())
		if err != nil {
			log.Println(err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(CreateResponse{ID: id})
	}
}

func handleUploadPiece(db *sql.DB, dataDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if err != nil || offset < 0 {
			log.Println(err)
			http.Error(w, "invalid Upload-Offset", http.StatusBadRequest)
			return
		}

		var size, saved int64
		err = db.QueryRow("SELECT size, saved FROM uploads WHERE id = ?", id).Scan(&size, &saved)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "upload not found", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Println(err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if offset != saved {
			http.Error(w, "missing piece", http.StatusConflict)
			return
		}

		path := filepath.Join(dataDir, "partial", id)

		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			log.Println(err)
			http.Error(w, "file error", http.StatusInternalServerError)
			return
		}
		defer file.Close()

		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			log.Println(err)
			http.Error(w, "file error", http.StatusInternalServerError)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, size-offset)
		n, err := io.Copy(file, r.Body)
		if err != nil {
			log.Println(err)
			http.Error(w, "Error copying body", http.StatusInternalServerError)
			return
		}

		err = file.Sync()
		if err != nil {
			log.Println(err)
			http.Error(w, "Sync error", http.StatusInternalServerError)
			return
		}

		newSaved := offset + n
		if _, err = db.Exec(`UPDATE uploads SET saved = ?, updated_at = ? WHERE id = ?`, newSaved, time.Now().Unix(), id); err != nil {
			log.Println(err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Upload-Offset",
			strconv.FormatInt(newSaved, 10))
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleUploadCheck(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var size, saved int64
		err := db.QueryRow(`SELECT size, saved FROM uploads WHERE id = ?`, id).Scan(&size, &saved)
		if errors.Is(err, sql.ErrNoRows) {
			log.Println(err)
			http.Error(w, "upload not found", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Println(err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Upload-Offset", strconv.FormatInt(saved, 10))
		w.Header().Set("Upload-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
	}
}
