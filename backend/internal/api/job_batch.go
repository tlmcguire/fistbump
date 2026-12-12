package api

import (
	"errors"
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func checkJobBatchIDs(field string, ids []int64, emptyOK bool) error {
	if ids == nil || (!emptyOK && len(ids) == 0) || len(ids) > 200 {
		return validationError(field, "Use a selection of up to 200 records.")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id < 1 || seen[id] {
			return validationError(field, "Select each record only once.")
		}
		seen[id] = true
	}
	return nil
}

func (s *Server) jobDeletePreview(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []int64 `json:"job_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := checkJobBatchIDs("job_ids", body.IDs, false); err != nil {
		return err
	}
	out, err := s.store.PreviewJobDeletion(r.Context(), body.IDs)
	if err != nil {
		return storeError(err, "Job")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) jobBatch(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Action       string  `json:"action"`
		Status       string  `json:"status"`
		IDs          []int64 `json:"job_ids"`
		Applications []int64 `json:"confirmed_application_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := checkJobBatchIDs("job_ids", body.IDs, false); err != nil {
		return err
	}
	switch body.Action {
	case "archive", "remove", "restore":
	case "stage":
		if err := checkStage(body.Status); err != nil {
			return err
		}
	case "delete":
		if r.Context().Value(agentIdentityKey{}) != nil {
			return validationError("action", "Use the deletion proposal tool and approve the records in Fistbump.")
		}
		if err := checkJobBatchIDs("confirmed_application_ids", body.Applications, true); err != nil {
			return err
		}
	default:
		return validationError("action", "Choose an available job action.")
	}
	out, err := s.store.BatchJobs(r.Context(), body.Action, body.IDs, body.Applications, body.Status)
	if errors.Is(err, store.ErrJobDeletionChanged) {
		return conflict("The linked applications changed. Review the selection and confirm again.")
	}
	if err != nil {
		return storeError(err, "Job")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
