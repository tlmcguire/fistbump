package api

import "net/http"

func (s *Server) item100Run(w http.ResponseWriter, r *http.Request) error {
 writeJSON(w, http.StatusOK, map[string]any{"item": 100, "ok": true})
 return nil
}
