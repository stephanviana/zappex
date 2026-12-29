package creativerules

import (
	"errors"
	"io/fs"
)

func isMissing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// A selected package takes precedence over the bundled distribution. Reads
// never create directories or change the selected version.
func PreviewPackage(raw []byte) (PackageInfo, error) {
	inspected, err := inspectArchive(raw)
	return inspected.info, err
}
