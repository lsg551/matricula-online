// Package defaults contains (despite others) global default values.
package defaults

// This file contains utility functions to determine default paths
// for downloaded church register images.

import (
	"crypto/sha256"
	"fmt"
	"mime"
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

// ImageFilename determines a suitable filename for the given [matricula.Image].
//
// It uses the filename from the image's URL if the URL has a safe one, or falls
// back to a stable name derived from a hash.
func ImageFilename(img *matricula.Image) (string, error) {
	if imgURL, err := url.Parse(img.URL); err == nil {
		if name, err := util.URLFilename(*imgURL); err == nil {
			return name, nil
		}
	}
	// fallback: derive a stable, unique name from the URL
	sum := sha256.Sum256([]byte(img.URL))
	return fmt.Sprintf("%x%s",
		sum[:8],
		imageExtension(img.ResponseHeaders.Get("Content-Type")),
	), nil
}

// imageExtension maps an image content type to a file extension, defaulting to
// ".jpg" (Matricula serves JPEGs).
func imageExtension(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = contentType
	}
	switch mediaType {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/tiff":
		return ".tiff"
	default:
		return ".jpg"
	}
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
	// A second prefix may be absolute: ImageSubdirectory joins it with a leading
	// separator, and filepath.Join(".", "/abs/…") would drop that leading
	// separator. Anchor absolute prefixes instead of dot.
	root := "."
	if len(prefixes) > 0 && filepath.IsAbs(prefixes[0]) {
		root = string(filepath.Separator)
	}
	path := filepath.Join(root, subdirs, filename)
	path, err = filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("determine absolute path: %w", err)
	}
	return path, nil
}
