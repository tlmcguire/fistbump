package api

import "net/http"

func (s *Server) item99Run(w http.ResponseWriter, r *http.Request) error {
 writeJSON(w, http.StatusOK, map[string]any{"item": 99, "ok": true})
 return nil
}
