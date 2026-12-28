package server

import "net/http"

func (s *Server) handleCreativeContext(w http.ResponseWriter, r *http.Request) {
	// Reading the external directory does not publish or rewrite the library.
	catalog, err := s.libStore.Catalog()
	if err != nil {
		writeError(w, err)
		return
	}
	status, err := catalog.Status()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": catalog.Files, "hash": status.DraftHash, "configured": status.Configured, "sources": catalog.Sources, "problem": status.Problem})
}
