package backup

import (
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/types"
	"gorm.io/gorm"
)

// info stores general information about the backup and serves as a cache for
// central stats. It's kept as a singleton in the database (this is important
// so some actions don't have to calculate these stats on the fly).
type info struct {
	gorm.Model
	VersionWhenCreated string // matricula version that created the backup
	VersionWhenUpdated string // matricula version that last updated the backup

	DataStoreRoot string // root directory where the images are stored locally

	// TODO: rename Tracked*
	NumParishes        int // number of parishes in the backup
	NumChurchRegisters int // number of church registers in the backup
	NumImages          int // number of images tracked in the backup

	// cumulative size of all images in bytes counted by their Content-Length header
	EstimatedSize int64 // TODO: rename `TrackedImagesBytes`

	// TODO: rename `DownloadedImages`
	NumDownloads  int   // number of images that have been downloaded and stored locally
	TotalDiskSize int64 // total disk size of all downloaded images in bytes // TODO: rename `DownloadedImagesBytes`

	LastCacheUpdate time.Time // when the cache was last updated
	LastSync        time.Time // when the backup was last synchronized with the remote state
}

type parish struct {
	gorm.Model
	types.ParishMetadata `gorm:"embedded"`
	URL                  string
	*types.Coordinates   `gorm:"embedded"`
	ExternalReference    *string

	Registers []register // association to its [registers]
}

type register struct {
	gorm.Model
	types.ChurchRegister `gorm:"embedded"`

	ParishID uint   // foreign key to [parish]
	Parish   parish // association to its [parish]

	NumImages int     // number of images in the register
	Images    []image // association to its [images]
}

type image struct {
	gorm.Model

	RegisterID uint     // foreign key to [register]
	Register   register // association to its [register]

	URL   string // URL of the image on Matricula Online
	Label string // display name of the image on Matricula Online

	matricula.ImageMetadata `gorm:"embedded"`

	Downloaded bool // whether the image has been downloaded and stored locally

	Path string // path to the locally stored image files (if donwloaded); relative to [info.DataStoreRoot]
	Size int64  // size of the image file in bytes (if donwloaded)
}
