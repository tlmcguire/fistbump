package api

import (
	"context"
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
)

// Item 117: per-task model routing. A task (triage, tailor, draft) may name its
// own model; otherwise it falls back to the selected model, then the hardware
// recommendation. Settings hold ai.model.<task> ids; this resolves them.
func (s *Server) modelRouting(w http.ResponseWriter, r *http.Request) error {
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return storeError(err, "Settings")
	}
	known := map[string]bool{}
	for _, m := range ai.Catalog() {
		known[m.ID] = true
	}
	resolve := func(key string) string {
		if id, _ := values[key].(string); id != "" && known[id] {
			return id
		}
		return ""
	}
	def := resolve("ai.selected_model")
	if def == "" {
		if rec, ok := ai.Recommend(ai.TotalRAM(), ai.FreeRAM(), ai.Catalog()); ok {
			def = rec.ModelID
		}
	}
	pick := func(task string) string {
		if id := resolve("ai.model." + task); id != "" {
			return id
		}
		return def
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"default": def,
		"triage":  pick("triage"),
		"tailor":  pick("tailor"),
		"draft":   pick("draft"),
	})
	return nil
}

// forTask marks ctx with the model chosen for a task: triage, tailor or draft.
func (s *Server) forTask(ctx context.Context, task string) context.Context {
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return ctx
	}
	id, _ := values["ai.model."+task].(string)
	return ai.WithModel(ctx, id)
}
