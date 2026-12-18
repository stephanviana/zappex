package server

import (
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/orders"
	"net/http"
)

func (s *Server) handleCreativeContext(w http.ResponseWriter, r *http.Request) {
	// Reading the external directory does not publish or rewrite the library.
	files, err := library.DraftFiles(s.cfg.Paths.LibraryDir)
	if err != nil {
		writeError(w, err)
		return
	}
	hash, err := orders.ContentHash(files)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files, "hash": hash, "configured": len(files) > 0})
}
