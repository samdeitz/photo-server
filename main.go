package main

import (
	"fmt"
	"log"
	"net/http"
)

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
