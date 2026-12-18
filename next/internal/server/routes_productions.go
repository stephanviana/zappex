package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"flow-batch-automator/desktop/internal/media"
	"flow-batch-automator/desktop/internal/orders"
	"flow-batch-automator/desktop/internal/security"
)

func (s *Server) handleProductionCreate(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxLibraryBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var plan orders.Production
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, security.BadRequest("Envie um único plano JSON."))
		return
	}
	result, err := orders.CreateProduction(r.Context(), s.db, plan)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
func (s *Server) handleVideosList(w http.ResponseWriter, r *http.Request) {
	videos, err := media.List(r.Context(), s.db)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, videos)
}
