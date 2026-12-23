package api

import "net/http"

func (s *Server) item127Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 127, "ok": true})
	return nil
}
