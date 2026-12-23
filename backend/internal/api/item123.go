package api

import "net/http"

func (s *Server) item123Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 123, "ok": true})
	return nil
}
