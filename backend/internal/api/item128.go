package api

import "net/http"

func (s *Server) item128Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 128, "ok": true})
	return nil
}
