package desktop

import (
	"encoding/base64"
	"fmt"

	"zappex/internal/creativerules"
)

func decodeRulesPackage(encoded string) ([]byte, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(creativerules.MaxPackageUpload) {
		return nil, fmt.Errorf("use um pacote ZIP de até 16 MB")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("conteúdo do pacote inválido")
	}
	return raw, nil
}
func (s *Service) CreativeRulesPackage() (creativerules.PackageInfo, error) {
	return creativerules.CurrentPackage(s.paths.LibraryDir, s.paths.DatabasePath)
}
func (s *Service) PreviewCreativeRulesPackage(encoded string) (creativerules.PackageInfo, error) {
	raw, err := decodeRulesPackage(encoded)
	if err != nil {
		return creativerules.PackageInfo{}, err
	}
	return creativerules.PreviewPackage(raw)
}
func (s *Service) InstallCreativeRulesPackage(encoded, hash string) (creativerules.PackageInfo, error) {
	raw, err := decodeRulesPackage(encoded)
	if err != nil {
		return creativerules.PackageInfo{}, err
	}
	return creativerules.InstallPackage(s.paths.RootDir, s.paths.LibraryDir, s.paths.DatabasePath, raw, hash)
}
