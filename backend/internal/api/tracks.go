package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/render"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 52: career tracks. A track is a named lineage of saved resumes; tailoring, the library and the version
// list are scoped to the active track (the resume.active_track setting). The default track (1) holds
// everything that existed before tracks, and cannot be removed.

// trackFilter reads ?track=N: absent or 0 means every track.
func trackFilter(r *http.Request) (int64, error) {
	v := strings.TrimSpace(r.URL.Query().Get("track"))
	if v == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id < 0 {
		return 0, validationError("track", "track must be a career track id")
	}
	return id, nil
}

func trackName(v string) (string, error) {
	name := strings.TrimSpace(v)
	if name == "" {
		return "", validationError("name", "Name the track")
	}
	if len([]rune(name)) > 60 {
		return "", validationError("name", "The name is too long (60 characters at most)")
	}
	return name, nil
}

func (s *Server) trackList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListTracks(r.Context())
	if err != nil {
		return storeError(err, "Track")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// POST /v1/career-tracks {name, from_master?}: from_master (the default) saves the current master resume as
// the track's first version, so tailoring in the track has a base to start from.
func (s *Server) trackCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name       string `json:"name"`
		FromMaster *bool  `json:"from_master"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	name, err := trackName(body.Name)
	if err != nil {
		return err
	}
	fromMaster := body.FromMaster == nil || *body.FromMaster
	var out models.CareerTrack
	err = s.store.WithTx(r.Context(), func(tx *store.Store) error {
		track, err := tx.CreateTrack(r.Context(), name)
		if err != nil {
			return err
		}
		if fromMaster {
			m, err := tx.GetMaster(r.Context())
			if err == nil && m.Profile != nil {
				if _, err := tx.CreateResume(r.Context(), models.ResumeVersion{VersionLabel: name + " master", Content: render.Master(m), TrackID: track.ID}); err != nil {
					return err
				}
			}
		}
		out, err = tx.GetTrack(r.Context(), track.ID)
		return err
	})
	if errors.Is(err, store.ErrConflict) {
		return conflict("A track with that name already exists")
	}
	if err != nil {
		return storeError(err, "Track")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) trackRename(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	name, err := trackName(body.Name)
	if err != nil {
		return err
	}
	out, err := s.store.RenameTrack(r.Context(), id, name)
	if errors.Is(err, store.ErrConflict) {
		return conflict("A track with that name already exists")
	}
	if err != nil {
		return storeError(err, "Track")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// DELETE /v1/career-tracks/{id}: its resumes move to the default track; if it was the active track, the
// default becomes active.
func (s *Server) trackDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if id == store.DefaultTrackID {
		return conflict("The default track cannot be removed")
	}
	if err := s.store.DeleteTrack(r.Context(), id); err != nil {
		return storeError(err, "Track")
	}
	if settings, err := s.store.GetSettings(r.Context()); err == nil {
		if active, _ := settings["resume.active_track"].(int); int64(active) == id {
			_ = s.store.PutSettings(r.Context(), map[string]json.RawMessage{"resume.active_track": json.RawMessage("1")})
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
