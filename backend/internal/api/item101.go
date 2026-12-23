package api

import "net/http"

func (s *Server) item101Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 101, "ok": true})
	return nil
}
