package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

const submittedPacketMax = 8 << 20

func submittedPacketJob(content []byte) int64 {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil || len(archive.File) > 5 {
		return 0
	}
	seen := make(map[string]bool)
	var jobID int64
	for _, file := range archive.File {
		if seen[file.Name] {
			return 0
		}
		seen[file.Name] = true
		switch file.Name {
		case "resume.pdf", "resume.docx", "listing.md", "drafts.md":
		case "packet.json":
			if file.UncompressedSize64 > 16<<10 {
				return 0
			}
			reader, err := file.Open()
			if err != nil {
				return 0
			}
			raw, err := io.ReadAll(io.LimitReader(reader, 16<<10+1))
			reader.Close()
			var manifest struct {
				Schema           int   `json:"schema"`
				JobID            int64 `json:"job_id"`
				TailoredResumeID int64 `json:"tailored_resume_id"`
			}
			if err != nil || len(raw) > 16<<10 || json.Unmarshal(raw, &manifest) != nil || manifest.Schema != 1 || manifest.TailoredResumeID <= 0 {
				return 0
			}
			jobID = manifest.JobID
		default:
			return 0
		}
	}
	if !seen["resume.pdf"] || !seen["resume.docx"] || !seen["listing.md"] {
		return 0
	}
	return jobID
}

func (s *Server) recordSubmittedPacket(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var input struct {
		Archive []byte `json:"archive"`
	}
	if err := decodeJSONLimit(w, r, &input, submittedPacketMax*4/3+1024); err != nil {
		return err
	}
	if len(input.Archive) > submittedPacketMax {
		return validationFailed("Choose a packet ZIP up to 8 MB.")
	}
	jobID := submittedPacketJob(input.Archive)
	if jobID <= 0 {
		return validationFailed("Choose a Fistbump application packet ZIP.")
	}
	checksum := sha256.Sum256(input.Archive)
	digest := hex.EncodeToString(checksum[:])
	if err := s.store.SaveSubmittedPacket(r.Context(), id, jobID, digest, input.Archive); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return validationFailed("This packet belongs to a different job or the application no longer exists.")
		}
		return storeError(err, "Application packet")
	}
	writeJSON(w, http.StatusOK, map[string]string{"sha256": digest})
	return nil
}

func (s *Server) downloadSubmittedPacket(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	archive, err := s.store.SubmittedPacket(r.Context(), id)
	if err != nil {
		return storeError(err, "Submitted packet")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string][]byte{"archive": archive})
	return nil
}
