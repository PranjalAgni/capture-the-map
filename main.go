package main

import (
	"fmt"
	"log"
	"net/http"
)

func health(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Capture the Map is running")
}

func main() {
	http.HandleFunc("/health", health)

	log.Println("Listening on http://localhost:7777")
	log.Fatal(http.ListenAndServe("localhost:7777", nil))
}
