package api

import (
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

const maxAgentCatalogBatch = 20

func (s *Server) agentCatalogImportBatch(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Listings []catalogImportInput `json:"listings"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if len(body.Listings) == 0 || len(body.Listings) > maxAgentCatalogBatch {
		return validationError("listings", "Import between 1 and 20 listings at a time.")
	}
	listings := make([]store.CatalogListing, 0, len(body.Listings))
	for _, input := range body.Listings {
		if input.SaveJob {
			return validationError("save_job", "Use the batch save tool after importing.")
		}
		listing, err := normalizeCatalogImport(input)
		if err != nil {
			return err
		}
		listings = append(listings, listing)
	}
	ctx := r.Context()
	out := make([]store.CatalogListing, 0, len(listings))
	if err := s.store.WithTx(ctx, func(tx *store.Store) error {
		for _, listing := range listings {
			imported, err := tx.ImportIntoCollection(ctx, listing)
			if err != nil {
				return err
			}
			imported.RawText = ""
			out = append(out, imported)
		}
		return nil
	}); err != nil {
		return storeError(err, "Catalog listing")
	}
	writeJSON(w, http.StatusOK, struct {
		Listings []store.CatalogListing `json:"listings"`
	}{out})
	return nil
}

func (s *Server) agentCatalogSaveBatch(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []int64 `json:"catalog_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if len(body.IDs) == 0 || len(body.IDs) > maxAgentCatalogBatch {
		return validationError("catalog_ids", "Save between 1 and 20 listings at a time.")
	}
	if err := checkJobBatchIDs("catalog_ids", body.IDs, false); err != nil {
		return err
	}
	ctx := r.Context()
	listings := make([]store.CatalogListing, 0, len(body.IDs))
	for _, id := range body.IDs {
		listing, err := s.store.CatalogListing(ctx, id)
		if err != nil {
			return storeError(err, "Catalog listing")
		}
		listings = append(listings, listing)
	}
	out := make([]models.Job, 0, len(listings))
	if err := s.store.WithTx(ctx, func(tx *store.Store) error {
		for _, listing := range listings {
			job, err := s.saveCatalogListing(ctx, tx, listing)
			if err != nil {
				return err
			}
			job.RawText, job.Description = nil, nil
			out = append(out, job)
		}
		return nil
	}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Jobs []models.Job `json:"jobs"`
	}{out})
	return nil
}
