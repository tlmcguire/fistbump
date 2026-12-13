package ai

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
)

// Model is one entry of the catalog of models the app can download.
type Model struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	// Role is what the engines do with the model: "" (or "chat") is a generation model,
	// RoleEmbedding produces vectors for semantic search and is never offered as a chat engine.
	Role      string `json:"role,omitempty"`
	Repo      string `json:"repo"`
	File      string `json:"file"`
	Revision  string `json:"revision"` // a commit hash, so the file never changes under us
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	MinRAMGB  int    `json:"min_ram_gb"`
	License   string `json:"license"`
}

// RoleEmbedding marks a model the engines use to produce vectors, not to write text.
const RoleEmbedding = "embedding"

// IsEmbedding reports whether this model is a semantic-search embedding model.
func (m Model) IsEmbedding() bool { return m.Role == RoleEmbedding }

//go:embed catalog.json
var catalogJSON []byte

var catalog = mustCatalog()

func mustCatalog() []Model {
	var out []Model
	if err := json.Unmarshal(catalogJSON, &out); err != nil {
		panic("ai: bad catalog.json: " + err.Error())
	}
	return out
}

// Catalog returns a copy of every model the app can download, default first.
func Catalog() []Model {
	return append([]Model(nil), catalog...)
}

// FindModel returns the catalog entry with this id.
func FindModel(id string) (Model, bool) {
	for _, m := range catalog {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// EmbeddingModel returns the embedding model this computer uses for semantic search. When
// preferred names an embedding model that is installed here, that one wins — it is the user's
// choice; otherwise the first catalog embedding model installed here wins, so catalog order
// keeps the default deterministic. It returns false when no embedding model is installed.
func EmbeddingModel(dataDir, preferred string) (Model, bool) {
	if preferred != "" {
		if m, ok := FindModel(preferred); ok && m.IsEmbedding() && Installed(dataDir, m.ID) {
			return m, true
		}
	}
	for _, m := range catalog {
		if m.IsEmbedding() && Installed(dataDir, m.ID) {
			return m, true
		}
	}
	return Model{}, false
}

// URL is where the model file is downloaded from, pinned to its revision.
func (m Model) URL() string {
	return "https://huggingface.co/" + m.Repo + "/resolve/" + m.Revision + "/" + m.File
}

// ModelsDir is the folder in the data dir that holds downloaded models.
func ModelsDir(dataDir string) string { return filepath.Join(dataDir, "models") }

// Path is where the finished model file lives.
func (m Model) Path(dataDir string) string { return filepath.Join(ModelsDir(dataDir), m.File) }

// Installed reports whether the model file is in place with the catalog size.
func Installed(dataDir, id string) bool {
	m, ok := FindModel(id)
	if !ok {
		return false
	}
	info, err := os.Stat(m.Path(dataDir))
	return err == nil && info.Mode().IsRegular() && info.Size() == m.SizeBytes
}

// FitsThisMachine compares the model's RAM need with this computer's total RAM. When the total
// cannot be read it reports true, so an unknown machine is not locked out.
func FitsThisMachine(m Model) bool {
	total := TotalRAM()
	if total == 0 {
		return true
	}
	return total >= uint64(m.MinRAMGB)<<30
}
