package desktop

import (
	"zappex/internal/creativerules"
	"zappex/internal/library"
)

type FormatDocument struct {
	Text string `json:"text"`
	Hash string `json:"hash"`
}

func (s *Service) ReadCreativeRules() (FormatDocument, error) {
	catalog, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).Catalog()
	if err != nil {
		return FormatDocument{}, err
	}
	hash, err := library.FilesHash(catalog.Files)
	return FormatDocument{Text: catalog.Files[library.BaseDocument], Hash: hash}, err
}

func (s *Service) ReadFormat(id string) (FormatDocument, error) {
	catalog, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).Catalog()
	if err != nil {
		return FormatDocument{}, err
	}
	path, err := catalog.FormatPath(id)
	if err != nil {
		return FormatDocument{}, err
	}
	hash, err := library.FilesHash(catalog.Files)
	return FormatDocument{Text: catalog.Files[path], Hash: hash}, err
}

func (s *Service) SavePersonalFormat(id, text, expected string, create bool) error {

	_, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).SaveFormat(id, text, expected, create)
	return err
}

func (s *Service) ReadGeneralRules() (library.GeneralRules, error) {
	return creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).GeneralRules()
}
func (s *Service) SaveGeneralRules(mode, text, expected string) (library.GeneralRules, error) {
	return creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).SaveGeneralRules(mode, text, expected)
}

func (s *Service) CreatePersonalFormatCopy(id, text, expected, sourceID string) error {
	return creativerules.CreatePersonalCopy(s.paths.LibraryDir, s.paths.DatabasePath, id, text, expected, sourceID)
}
