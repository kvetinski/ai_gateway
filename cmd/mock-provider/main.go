package main

import (
	"aigateway/internal/mock"
	"log"
	"net/http"
	"time"
)

func main() {
	srv := http.Server{Addr: ":8081", Handler: mock.New(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
