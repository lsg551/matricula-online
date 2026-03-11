package backup

// =============================================================================
// Events for [Backup.UpdateCache]
// =============================================================================

type CacheUpdateEvent interface {
	cacheUpdateEventMarker()
}

// CacheUpdateEventError is emitted for general errors and/or where the
// parish's identity could not yet be determined.
type CacheUpdateEventError struct {
	Error error
}

// CacheUpdateEventTotalKnown is emitted once when the total number of search
// results / parishes to process is known for the first time.
type CacheUpdateEventTotalKnown struct{ Total int }

// CacheUpdateEventNewParish is emitted when a new (!) parish is discovered
// that is not yet tracked in the local database. This event is followed by
// multiple [CacheUpdateEventProgress] and exactly one [CacheUpdateEventFinished]
// events for the same parish.
type CacheUpdateEventNewParish struct {
	ParishUrl string
}

// CacheUpdateEventRediscovered is emitted when a parish is re-discovered,
// i.e. already tracked in the database. No more events will be emitted for
// this parish.
type CacheUpdateEventRediscovered struct {
	ParishUrl string
}

// CacheUpdateEventProgress is emitted repeatedly during the cache update process
// and carries the latest information about the progress of the discovery
// process for a parish.
type CacheUpdateEventProgress struct {
	ParishUrl       string
	ReferenceOnly   bool  // none of the other fields (except Url) will be set if true
	NumRegisters    int   // number true church registers in the parish
	NumPlaceholders int   // number of placeholder church registers in the parish
	NumSources      int   // number of sources (images) in the parish
	BytesCumulative int64 // cumulative size of discovered sources in bytes
}

// CacheUpdateEventFinished is emitted once to signal the end of the
// discovery process for a parish. If Error is nil, the parish has been
// discovered successfully. Otherwise, the discovery process for the parish has
// been stopped due to the error, and some registers/sources may not have been
// discovered.
type CacheUpdateEventFinished struct {
	ParishUrl string
	Error     error
}

func (CacheUpdateEventError) cacheUpdateEventMarker()        {}
func (CacheUpdateEventTotalKnown) cacheUpdateEventMarker()   {}
func (CacheUpdateEventNewParish) cacheUpdateEventMarker()    {}
func (CacheUpdateEventRediscovered) cacheUpdateEventMarker() {}
func (CacheUpdateEventProgress) cacheUpdateEventMarker()     {}
func (CacheUpdateEventFinished) cacheUpdateEventMarker()     {}

// =============================================================================
// Events for [Backup.Sync]
// =============================================================================

type SyncEvent interface {
	syncEventMarker()
}

// SyncEventError is emitted for general errors not related to a specific
// parish download.
type SyncEventError struct {
	// optional url of the parish related to the error, if applicable; non fatal
	ParishUrl string
	Error     error
}

// SyncEventStartDownload is emitted once per parish and marks the start of
// the downloading process for that parish. It contains metadata about the
// targets of the download process, i.e. the number of images to download etc.
type SyncEventStartDownload struct {
	ParishUrl string // url of the parish for which the download is starting
	NumImages int    // number of images to download for the parish
	Size      int64  // size of all images to download for the parish in bytes // TODO: rename to `BytesTarget`
}

// SyncEventProgress is emitted repeatedly during the download process of a
// parish and carries new information about the progress of the download.
type SyncEventProgress struct {
	ParishUrl      string
	NumDone        int   // number of images downloaded yet // TODO: rename `NumDownloaded`
	SizeDownloaded int64 // cumulative size of downloaded images in bytes // TODO: rename `BytesDownloaded`
}

// SyncEventFinishDownload is emitted once per parish and marks the end of the
// downloading process for that parish. If Error is nil, all images have been
// downloaded successfully. Otherwise, the download process for the parish has
// been stopped due to the error, and some images may not have been downloaded.
type SyncEventFinishDownload struct {
	ParishUrl string
	Error     error
}

func (SyncEventError) syncEventMarker()          {}
func (SyncEventStartDownload) syncEventMarker()  {}
func (SyncEventFinishDownload) syncEventMarker() {}
func (SyncEventProgress) syncEventMarker()       {}
