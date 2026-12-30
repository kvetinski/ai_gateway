package api

import (
	"aigateway/internal/config"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func New(c config.Config) http.Handler {
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	r.Get("/healthz", ok)
	r.Get("/readyz", ok)
	return r
}
