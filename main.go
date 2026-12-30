package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
)

func validSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func main() {
	dataDir := flag.String("data", "./data", "folder for photos and the database")
	listen := flag.String("listen", "127.0.0.1:8091", "address to listen on")
	flag.Parse()
	db, err := openDB(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := finishPending(db, *dataDir); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", handleStatus(db))
	mux.HandleFunc("POST /v1/photos/check", handleCheck(db))
	mux.HandleFunc("POST /v1/uploads", handleCreateUpload(db))
	mux.HandleFunc("PATCH /v1/uploads/{id}", handleUploadPiece(db, *dataDir))
	mux.HandleFunc("HEAD /v1/uploads/{id}", handleUploadCheck(db))

	fmt.Print("Server Started...\n")
	fmt.Printf("Listening on %s\n", *listen)

	log.Fatal(http.ListenAndServe(*listen, mux))
}
