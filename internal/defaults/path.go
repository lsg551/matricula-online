// Package defaults contains (despite others) global default values.
package defaults

// This file contains utility functions to determine default paths
// for downloaded church register images.

import (
	"fmt"
	"net/url"
	"path/filepath"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/util"
)

// ImageSubdirectory constructs a suitable path hierarchy of subdirectories for
// the given church register url [matricula.URL]. Optional prefixes are
// prepended to the path.
//
// The idea is to use subdirectories to structure the downloaded images in a
// way that reflects the hierarchy of the church register's URL, which
// typically includes country, diocese, parish, and register name.
//
// Example:
//
//	ImageSubdirectory("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/")
//	"/deutschland/dresden/chemnitz/02"
//
//	ImageSubdirectory("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/", "matricula-online")
//	"/matricula-online/deutschland/dresden/chemnitz/02"
func ImageSubdirectory(register matricula.URL, prefixes ...string) (string, error) {
	segments, err := register.Parts()
	if err != nil {
		return "", err
	}
	urlType, err := register.Resource()
	if err != nil {
		return "", err
	}
	if urlType != matricula.URLResourceRegister {
		return "", fmt.Errorf("expected church register url, got %q", register)
	}
	if len(prefixes) > 0 {
		prefix := filepath.Join(prefixes...)
		return filepath.Join(prefix, segments.Country, segments.Diocese, segments.Parish, segments.Register), nil
	} else {
		return filepath.Join(segments.Country, segments.Diocese, segments.Parish, segments.Register), nil
	}
}

// ImageFilename tries to determines a suitable filename for the given
// [matricula.Image].
//
// Heuristic:
//  1. Use the image's URL, if it includes a filename
//  2. Use the Content-Disposition header, if present
//  3. Use the image's title/name/label (often cryptic or not path-friendly)
//  4. Fallback to hash
func ImageFilename(img *matricula.Image) (string, error) {
	imgURL, err := url.Parse(img.URL)
	if err != nil {
		return "", fmt.Errorf("parse url %q: %w", img.URL, err)
	}

	u, err := util.URLFilename(*imgURL)
	if err != nil {
		return "", fmt.Errorf("extract filename from url %q: %w", img.URL, err)
	}

	// TODO: implement the other heuristics

	return u, nil
}

// ImageStorageLocation returns the absolute file path where the given image
// [matricula.Image] should be stored.
//
// Starting relative to the current working directory, it creates a
// subdirectory hierarchy via [ImageSubdirectory] that reflects the church
// register's url [matricula.URL] and determines a suitable filename for the
// image via [ImageFilename]. The final path is then constructed as
// "./{subdirectories...}/{filename}.{extenison}".
//
// Optional prefixes are prepended to the subdirectory path but before the
// current working directory, so that the final path would be
// "./{prefixes...}/{subdirectories...}/{filename}.{extension}".
func ImageStorageLocation(register matricula.URL, img *matricula.Image, prefixes ...string) (string, error) {
	subdirs, err := ImageSubdirectory(register, prefixes...)
	if err != nil {
		return "", fmt.Errorf("determine output dir: %w", err)
	}
	filename, err := ImageFilename(img)
	if err != nil {
		return "", fmt.Errorf("determine filename: %w", err)
	}
	path := filepath.Join(".", subdirs, filename)
	path, err = filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("determine absolute path: %w", err)
	}
	return path, nil
}
