package api

import "strings"

// agentChangeKinds says which of the app's data an agent route writes, so the renderer can
// redraw what an agent changed (item 64). A route missing here changes nothing the app shows:
// a read, a search, a preview or an export.
func agentChangeKinds(method, pattern string) []string {
	if method == "GET" {
		return nil
	}
	path := strings.TrimPrefix(strings.TrimPrefix(pattern, method+" "), "/v1/agent/")
	switch path {
	case "search", "semantic-search", "alerts/preview", "source-jobs/get", "jobs/parse",
		"resume/import", "resume/export", "catalog/{id}/verify", "lock/unlock", "lock/lock":
		return nil
	}
	if strings.HasSuffix(path, "/export") {
		return nil
	}
	switch {
	case strings.HasPrefix(path, "approvals/"):
		return []string{"approvals"}
	case strings.Contains(path, "/drafts"):
		return []string{"drafts"}
	case path == "source-jobs/save", strings.HasPrefix(path, "jobs"):
		return []string{"jobs"}
	case strings.HasPrefix(path, "catalog/collections"), path == "catalog", path == "catalog/import-batch":
		return []string{"catalog"}
	case strings.HasPrefix(path, "catalog/"):
		return []string{"catalog", "jobs"} // save and save-batch make saved jobs from catalog listings
	case strings.HasPrefix(path, "applications"):
		return []string{"applications"}
	case strings.HasPrefix(path, "events"):
		return []string{"calendar"}
	case strings.HasPrefix(path, "resume"):
		return []string{"resume"}
	case strings.HasPrefix(path, "revisions"), strings.HasPrefix(path, "tailored-resumes"):
		return []string{"tailored"}
	case strings.HasPrefix(path, "saved-searches"), strings.HasPrefix(path, "alerts"):
		return []string{"searches"}
	case path == "watchlist":
		return []string{"sources"}
	}
	return []string{"other"}
}

// publishAgentChange tells the app that an agent's request committed a change. The event
// names what kind of data changed and nothing else: no ids, bodies or resume text.
func (s *Server) publishAgentChange(method, pattern string) {
	kinds := agentChangeKinds(method, pattern)
	if len(kinds) == 0 || s.events == nil {
		return
	}
	s.events.Publish("data-changed", map[string]any{"origin": "agent", "kinds": kinds})
}
