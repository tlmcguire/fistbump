package ai

import "fmt"

// Recommendation says which model suits this computer and why, in words fit for the Settings screen.
type Recommendation struct {
	ModelID string
	Reason  string
	// Note is a second sentence when free memory is low; empty otherwise. It is kept apart so each sentence can be translated whole.
	Note string
	// Tight is true when even the smallest writing model is a squeeze on this memory.
	Tight bool
	// FreeLow is true when memory free right now is short of what the model needs, so the advice is to close
	// other apps before running it; the choice of model does not change, because free memory is noisy.
	FreeLow bool
}

const (
	// weightsHeadroom turns a model's file size into what it needs in memory: the weights plus the KV cache and runtime.
	weightsHeadroom = 1.3
	// comfortShare is how much of the total memory a model may take and still leave the system room to breathe.
	comfortShare = 0.6
)

// Recommend picks the largest writing model that fits comfortably in totalBytes, or the smallest one with a note when
// none does. freeBytes is memory available right now, 0 when unknown. It is pure and offline, and it names RAM and the
// model without promising speed. Embedding models are never recommended here.
func Recommend(totalBytes, freeBytes uint64, catalog []Model) (Recommendation, bool) {
	var chat []Model
	for _, m := range catalog {
		if !m.IsEmbedding() {
			chat = append(chat, m)
		}
	}
	if len(chat) == 0 {
		return Recommendation{}, false
	}
	need := func(m Model) uint64 { return uint64(float64(m.SizeBytes) * weightsHeadroom) }
	fits := func(m Model) bool {
		return totalBytes >= uint64(m.MinRAMGB)<<30 && float64(need(m)) <= float64(totalBytes)*comfortShare
	}
	var best *Model
	var smallest *Model
	for i := range chat {
		m := &chat[i]
		if smallest == nil || m.SizeBytes < smallest.SizeBytes {
			smallest = m
		}
		if fits(*m) && (best == nil || m.SizeBytes > best.SizeBytes) {
			best = m
		}
	}
	gb := float64(totalBytes) / (1 << 30)
	if totalBytes == 0 { // unreadable memory: do not lock anyone out, suggest the smallest
		return Recommendation{ModelID: smallest.ID, Reason: fmt.Sprintf("%s is the lightest writing model. I could not read this computer’s memory.", smallest.Name)}, true
	}
	r := Recommendation{}
	if best != nil {
		r.ModelID = best.ID
		r.Reason = fmt.Sprintf("This computer has %.0f GB of memory. %s fits comfortably.", gb, best.Name)
	} else {
		r.ModelID, r.Tight = smallest.ID, true
		r.Reason = fmt.Sprintf("This computer has %.0f GB of memory. %s is the lightest writing model, and memory will be tight. Close other apps while it runs.", gb, smallest.Name)
	}
	chosen := smallest
	for i := range chat {
		if chat[i].ID == r.ModelID {
			chosen = &chat[i]
		}
	}
	if freeBytes > 0 && freeBytes < need(*chosen) {
		r.FreeLow = true
		r.Note = "Memory free right now is low, so close other apps before you download or run it."
	}
	return r, true
}
