package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func (s *Server) catalogCollectionList(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.store.CatalogCollections(r.Context())
	if err != nil {
		return storeError(err, "Collection")
	}
	writeJSON(w, http.StatusOK, rows)
	return nil
}

func (s *Server) catalogCollectionPut(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		SearchQuery string `json:"search_query"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	c := store.CatalogCollection{
		Name: strings.TrimSpace(body.Name), Provider: strings.ToLower(strings.TrimSpace(body.Provider)), SearchQuery: strings.TrimSpace(body.SearchQuery),
	}
	if c.Name == "" || len(c.Name) > 120 {
		return validationError("name", "Enter a collection name between 1 and 120 bytes.")
	}
	switch c.Provider {
	case "web", "linkedin", "indeed", "handshake":
	default:
		return validationError("provider", "Choose web, linkedin, indeed, or handshake.")
	}
	if c.SearchQuery == "" || len(c.SearchQuery) > 500 {
		return validationError("search_query", "Enter search criteria between 1 and 500 bytes.")
	}

	var out store.CatalogCollection
	var err error
	if r.Method == http.MethodPut {
		c.ID, err = pathID(r)
		if err != nil {
			return err
		}
		out, err = s.store.UpdateCatalogCollection(r.Context(), c)
	} else {
		out, err = s.store.CreateCatalogCollection(r.Context(), c)
	}
	if errors.Is(err, store.ErrConflict) {
		return conflict("A collection already uses this name. Choose another name or update the existing collection.")
	}
	if err != nil {
		return storeError(err, "Collection")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) catalogCollectionDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteCatalogCollection(r.Context(), id); err != nil {
		return storeError(err, "Collection")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) catalogCollectionMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		IDs    []int64 `json:"catalog_ids"`
		Action string  `json:"action"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Action != "add" && body.Action != "remove" {
		return validationError("action", "Choose add or remove.")
	}
	if err := checkJobBatchIDs("catalog_ids", body.IDs, false); err != nil {
		return err
	}
	out, err := s.store.ChangeCollectionMembers(r.Context(), id, body.IDs, body.Action == "add")
	if err != nil {
		return storeError(err, "Collection or imported listing")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
