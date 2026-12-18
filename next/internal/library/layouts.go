package library

import (
	"fmt"
	"strings"
)

// SplitDocument previews a legacy document as modular files. It does not touch disk.
func SplitDocument(files map[string]string) (map[string]string, error) {
	if IsModular(files) {
		return files, nil
	}
	if len(files) != 1 || files[LibraryDocument] == "" {
		return nil, fmt.Errorf("A divisão exige somente biblioteca.md no layout original.")
	}
	sections, err := DocumentSections(files[LibraryDocument], legacyLayout())
	if err != nil {
		return nil, err
	}
	result := map[string]string{BaseDocument: BaseDocumentText(map[string]string{"common": sections["common"], "copy": sections["copy"], "image": sections["image"], "animation": sections["animation"]})}
	for _, id := range BuiltinFormatIDs {
		if text := sections[id]; strings.TrimSpace(text) != "" {
			result["formatos/"+id+".md"] = text
		}
	}
	if err := ValidateLibrary(result, nil); err != nil {
		return nil, err
	}
	return result, nil
}

// JoinDocument refuses metadata or custom formats that the old layout cannot represent.
func JoinDocument(files map[string]string) (map[string]string, error) {
	if len(files) == 1 && files[LibraryDocument] != "" {
		return files, nil
	}
	base, err := BaseSections(files[BaseDocument])
	if err != nil {
		return nil, err
	}
	accepted := map[string]bool{BaseDocument: true}
	for _, id := range BuiltinFormatIDs {
		path := "formatos/" + id + ".md"
		accepted[path] = true
		if text, ok := files[path]; ok {
			base[id] = text
		}
	}
	for path := range files {
		if !accepted[path] {
			return nil, fmt.Errorf("O layout de documento não representa %s sem perda. O original foi preservado.", path)
		}
	}
	result := map[string]string{LibraryDocument: DocumentText(base, legacyLayout())}
	if err := ValidateLibrary(result, nil); err != nil {
		return nil, err
	}
	return result, nil
}
