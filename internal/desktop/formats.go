package desktop

import (
	"errors"

	"flashflow/internal/creativerules"
	"flashflow/internal/library"
)

type FormatDocument struct {
	Text string `json:"text"`
	Hash string `json:"hash"`
}

func (s *Service) ReadFormat(id string) (FormatDocument, error) {
	catalog, err := creativerules.Store(s.paths.LibraryDir).Catalog()
	if err != nil {
		return FormatDocument{}, err
	}
	entries, err := catalog.Entries()
	if err != nil {
		return FormatDocument{}, err
	}
	for _, entry := range entries {
		if entry.ID == id {
			hash, err := library.FilesHash(catalog.Files)
			return FormatDocument{Text: catalog.Files[entry.Path], Hash: hash}, err
		}
	}
	return FormatDocument{}, errors.New("Formato indisponível. Atualize os formatos.")
}

func (s *Service) SavePersonalFormat(id, text, expected string, create bool) error {
	if id == "clone" {
		return errors.New("O identificador de clonagem é reservado.")
	}
	_, err := creativerules.Store(s.paths.LibraryDir).SaveFormat(id, text, expected, create)
	return err
}
