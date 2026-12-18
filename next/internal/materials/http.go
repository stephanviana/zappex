package materials

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/db"
	"github.com/google/uuid"
)

type HTTPService struct {
	databasePath string
	directory    string
}

func NewHTTPService(databasePath, directory string) *HTTPService {
	return &HTTPService{databasePath: databasePath, directory: directory}
}

func (s *HTTPService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !allowedOrigin(r.Header.Get("Origin")) {
		writeJSONError(w, http.StatusForbidden, "Origem não autorizada.")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodPost && path == "":
		s.handleUpload(w, r)
	case r.Method == http.MethodGet && path != "" && !strings.Contains(path, "/"):
		s.handleServe(w, r, path)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "Rota de material inválida.")
	}
}

func (s *HTTPService) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/octet-stream") {
		writeJSONError(w, http.StatusUnsupportedMediaType, "Envie o arquivo como application/octet-stream.")
		return
	}
	encoded := r.Header.Get("X-Flow-Filename")
	if len(encoded) > 1000 {
		writeJSONError(w, http.StatusBadRequest, "Nome de arquivo inválido.")
		return
	}
	rawName, err := url.PathUnescape(encoded)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Nome de arquivo inválido.")
		return
	}
	database, err := db.OpenReadWrite(r.Context(), s.databasePath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer database.Close()

	r.Body = http.MaxBytesReader(w, r.Body, VideoMaterialLimit+1)
	mat, err := Import(r.Context(), database, s.directory, r.Body, rawName)
	if err != nil {
		var coded *CodedError
		if errors.As(err, &coded) {
			writeJSONError(w, coded.Code, coded.Message)
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(mat)
}

func (s *HTTPService) handleServe(w http.ResponseWriter, r *http.Request, id string) {
	if _, err := uuid.Parse(id); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identificador de material inválido.")
		return
	}
	database, err := db.OpenReadOnly(s.databasePath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Material não encontrado.")
		return
	}
	defer database.Close()

	mat, file, err := OpenFile(r.Context(), database, s.directory, id)
	if err != nil {
		var coded *CodedError
		if errors.As(err, &coded) {
			writeJSONError(w, coded.Code, coded.Message)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", mat.MIME)
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, mat.ID))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, mat.Name, time.Time{}, file)
}

func allowedOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	return host == "127.0.0.1" || host == "localhost" || host == "wails.localhost"
}

func writeJSONError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
