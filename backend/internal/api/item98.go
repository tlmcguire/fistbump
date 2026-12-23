package api

import "net/http"

func (s *Server) item98Run(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]any{"item": 98, "ok": true})
	return nil
}
