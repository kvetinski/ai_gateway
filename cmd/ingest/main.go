package main

import (
	"aigateway/internal/config"
	"aigateway/internal/privacy"
	"aigateway/internal/rag"
	"aigateway/internal/storage"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := storage.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	idx := rag.Index{DB: db, AI: privacy.Client{URL: c.AIURL}}
	files, err := filepath.Glob("examples/runbooks/*.md")
	if err != nil || len(files) == 0 {
		log.Fatal("no runbooks")
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		if err = idx.Put(ctx, strings.TrimSuffix(filepath.Base(file), ".md"), string(raw)); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("indexed %d runbooks", len(files))
}
