package api

import "net/http"

func (s *Server) item120Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 120, "ok": true})
	return nil
}
