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

const maxPhotoSize = 200 << 20 // 200 MB

// returned by finishUpload when the file is not the one that was promised
var errMismatch = errors.New("sha256 does not match")

type CreateRequest struct {
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	OriginalName string `json:"original_name"`
}

type CreateResponse struct {
	ID string `json:"id"`
}

// ---------- HANDLERS ----------

// POST /v1/uploads -- Announce a photo and get an upload ID back
func handleCreateUpload(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Read the request, 64 KB at most
		var req CreateRequest
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			badRequest(w, "bad json")
			return
		}

		// CHECK INPUT -- Refuse anything missing or out of range
		if req.Size <= 0 || req.Size > maxPhotoSize {
			badRequest(w, "invalid file size, must be between 1 byte and 200MB")
			return
		}
		if !validSHA256(req.SHA256) {
			badRequest(w, "invalid sha256")
			return
		}
		if req.OriginalName == "" {
			badRequest(w, "missing original name")
			return
		}

		// Record the upload, saved starts at 0
		id := rand.Text()
		_, err := db.Exec(`INSERT INTO uploads
		(id, sha256, size, original_name, updated_at)
		VALUES (?, ?, ?, ?, ?)`,
			id, req.SHA256, req.Size, req.OriginalName, time.Now().Unix())
		if err != nil {
			serverError(w, "database error", err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(CreateResponse{ID: id})
	}
}

// PATCH /v1/uploads/{id} -- Receive the next piece of a photo
func handleUploadPiece(db *sql.DB, dataDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if err != nil || offset < 0 {
			badRequest(w, "invalid Upload-Offset")
			return
		}

		size, saved, ok := findUpload(w, db, id)
		if !ok {
			return
		}

		// CHECK POSITION -- The piece must start where the last one ended
		if offset != saved {
			http.Error(w, "wrong offset", http.StatusConflict)
			return
		}

		// If every byte is already here, only the finish step is left
		if saved == size {
			replyFinished(w, db, dataDir, id, size)
			return
		}

		// Write the piece, never more than what is left of the photo
		body := http.MaxBytesReader(w, r.Body, size-offset)
		n, err := writePiece(filepath.Join(dataDir, "partial", id), offset, body)
		if err != nil {
			serverError(w, "could not save piece", err)
			return
		}

		// RECORD PROGRESS -- Only after the bytes are safely on disk
		newSaved := offset + n
		_, err = db.Exec(`UPDATE uploads SET saved = ?, updated_at = ? WHERE id = ?`, newSaved, time.Now().Unix(), id)
		if err != nil {
			serverError(w, "database error", err)
			return
		}

		// That was the last piece
		if newSaved == size {
			replyFinished(w, db, dataDir, id, size)
			return
		}

		replySaved(w, newSaved)
	}
}

// HEAD /v1/uploads/{id} -- Tell the phone how much has arrived
func handleUploadCheck(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		size, saved, ok := findUpload(w, db, r.PathValue("id"))
		if !ok {
			return
		}
		w.Header().Set("Upload-Offset", strconv.FormatInt(saved, 10))
		w.Header().Set("Upload-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
	}
}

// ---------- UPLOAD STEPS ----------

// Look up an upload. If ok is false, the error reply has already been sent
func findUpload(w http.ResponseWriter, db *sql.DB, id string) (size, saved int64, ok bool) {
	err := db.QueryRow(`SELECT size, saved FROM uploads WHERE id = ?`, id).Scan(&size, &saved)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "upload not found", http.StatusNotFound)
		return 0, 0, false
	}
	if err != nil {
		serverError(w, "database error", err)
		return 0, 0, false
	}
	return size, saved, true
}

// Write one piece into the file at offset, and return how many bytes were written
func writePiece(path string, offset int64, body io.Reader) (int64, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.Copy(file, body)
	if err != nil {
		return 0, err
	}

	// Force the bytes onto the disk, Linux keeps them in memory otherwise
	return n, file.Sync()
}

// Check a complete upload and move it into the library. Safe to run twice
func finishUpload(db *sql.DB, dataDir, id string) error {
	// define old and new path to expect file
	path := filepath.Join(dataDir, "partial", id)
	newPath := filepath.Join(dataDir, "incoming", id)

	// Load file from partial first, if it does not exist there try loading from incoming
	actualSHA256, err := fileSHA256(path)
	if errors.Is(err, os.ErrNotExist) {
		path = newPath
		actualSHA256, err = fileSHA256(path)
	}
	if err != nil {
		return err
	}

	// Get upload information
	var uploadSHA256, originalName string
	var size int64
	err = db.QueryRow(`SELECT sha256, size, original_name FROM uploads WHERE id = ?`, id).Scan(&uploadSHA256, &size, &originalName)
	if err != nil {
		return err
	}

	// CHECK EQUALITY -- If unequal, delete upload file and record
	if actualSHA256 != uploadSHA256 {
		if err := removeUpload(db, path, id); err != nil {
			return err
		}
		return errMismatch
	}

	// CHECK IF PHOTO IS ALREADY RECORDED -> REMOVE UPLOAD IF SO
	var alreadyExists bool
	err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM photos WHERE sha256 = ?)`, actualSHA256).Scan(&alreadyExists)
	if err != nil {
		return err
	}
	if alreadyExists {
		return removeUpload(db, path, id)
	}

	// Move file from partial to incoming, does nothing if it is already there
	if err := os.Rename(path, newPath); err != nil {
		return err
	}

	// TRANSACTION -- ADD TO PHOTOS, REMOVE FROM UPLOADS
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`INSERT INTO photos
	(sha256, path, size, original_name, added_at)
	VALUES (?, ?, ?, ?, ?)`,
		actualSHA256, filepath.Join("incoming", id), size, originalName, time.Now().Unix())
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM uploads WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete an upload's record, then its file
func removeUpload(db *sql.DB, path, id string) error {
	if _, err := db.Exec(`DELETE FROM uploads WHERE id = ?`, id); err != nil {
		return err
	}
	return os.Remove(path)
}

func finishPending(db *sql.DB, dataDir string) error {
	rows, err := db.Query(`SELECT id FROM uploads WHERE saved = size`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}

	if err = rows.Err(); err != nil {
		return err
	}

	for _, id := range ids {
		err := finishUpload(db, dataDir, id)
		if err != nil {
			log.Println("could not finish upload", id+":", err)
		}
	}
	return nil
}

// ---------- REPLIES ----------

// Finish the upload and tell the phone how it went
func replyFinished(w http.ResponseWriter, db *sql.DB, dataDir, id string, size int64) {
	err := finishUpload(db, dataDir, id)
	if errors.Is(err, errMismatch) {
		log.Println(err)
		http.Error(w, "sha256 of the uploaded file does not match", http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		serverError(w, "error finalizing upload", err)
		return
	}
	replySaved(w, size)
}

// 204 -- The piece is saved, the next one starts at saved
func replySaved(w http.ResponseWriter, saved int64) {
	w.Header().Set("Upload-Offset", strconv.FormatInt(saved, 10))
	w.WriteHeader(http.StatusNoContent)
}

// 400 -- The phone sent something wrong
func badRequest(w http.ResponseWriter, msg string) {
	log.Println(msg)
	http.Error(w, msg, http.StatusBadRequest)
}

// 500 -- Something broke on the server, the details only go in the log
func serverError(w http.ResponseWriter, msg string, err error) {
	log.Println(msg+":", err)
	http.Error(w, msg, http.StatusInternalServerError)
}
