package defaults

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/lsg551/matricula-online/pkg/matricula"
)

// OutDirStructure defines how the output directory for downloaded
// church registers should be structured.
//
// Church registers can be downloaded in various ways:
//   - individual pages
type OutDirStructure int

const (
	// all images in a single directory
	FlatOutDir OutDirStructure = iota
	// images put into nested dirs /<country>/<diocese>/<parish>/<church_register>/
	NestedOutDir
)

var outDirStructureNames = map[OutDirStructure]string{
	FlatOutDir:   "flat",
	NestedOutDir: "nested",
}

func (s OutDirStructure) String() string { return outDirStructureNames[s] }

func ParseOutDirStructure(value string) (OutDirStructure, error) {
	for k, v := range outDirStructureNames {
		if v == value {
			return k, nil
		}
	}
	return 0, fmt.Errorf("invalid OutDirStructure %q", value)
}

// ChurchRegisterPath attempts to build a realative path for a given church
// register URL based on the provided [OutDirStructure].
// func ChurchRegisterPath(s OutDirStructure, url matricula.URL) (string, error) {

// 	if !url.IsChurchRegister() {
// 		return "", fmt.Errorf("the provided URL %q is not a valid church register URL", url.String())

// 	}

// 	switch s {
// 	case FlatOutDir:
// 		return ChurchRegisterOutDir(url)
// 	case NestedOutDir:
// 		parts := url.Parts()
// 		return filepath.Join(parts.country, parts.diocese, parts.parish, parts.churchRegister)

// 	}
// }

// ChurchRegisterFilename returns a default filename for a given church
// register URL. The filename is based on the URL and its `pg=N` query
// parameter.
// For example, this URL
// https://data.matricula-online.eu/de/deutschland/eichstaett/altdorf-b-titting/1-01/?pg=1
// Example:
//
//	filename := defaults.ChurchRegisterFilename(
func ChurchRegisterFilename(url matricula.URL) {}

func ChurchRegisterOutDir(url matricula.URL) string {
	CWD, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	filepath.Join(CWD)

	return ""
}
