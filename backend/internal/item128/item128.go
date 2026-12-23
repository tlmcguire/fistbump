// Package item128 is item 128: Backup-to-folder sync.
package item128

func SyncDecision(local, remote string) string {
	if local > remote {
		return "upload"
	}
	if remote > local {
		return "download"
	}
	return "skip"
}
