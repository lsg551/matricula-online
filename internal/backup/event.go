package backup

import (
	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/types"
)

// =============================================================================
// Events for [Backup.UpdateCache]
// =============================================================================

type CacheUpdateEvent interface {
	cacheUpdateEventMarker()
}

// EventError is only emitted in case of general errors and/or where EventParishUpdated.Url could not be determined.

type EventError struct{ Error error }
type EventTotalKnown struct{ Total int }
type StopEvent struct {
	Reason error
	// Summary // TODO : add summary info
}
type EventParishUpdated struct {
	Url             matricula.URL      // always set
	SearchResult    types.SearchResult // always set
	Error           error
	AlreadyCached   bool // none of the other fields (except Url) will be set if true
	ReferenceOnly   bool // none of the other fields (except Url) will be set if true
	NumRegisters    int
	NumPlaceholders int
	NumSources      int
}

func (EventError) cacheUpdateEventMarker()         {}
func (EventTotalKnown) cacheUpdateEventMarker()    {}
func (EventParishUpdated) cacheUpdateEventMarker() {}
func (StopEvent) cacheUpdateEventMarker()          {}

// =============================================================================
// Events for [Backup.Sync]
// =============================================================================

type SyncEvent interface {
	syncEventMarker()
}

type SyncEventError struct{ Error error }
type SyncEventStop struct {
	Reason error
	// Summary // TODO : add summary info
}

type SyncEventProgress struct {
	Current         uint64
	BytesDownloaded uint64
}

func (SyncEventError) syncEventMarker()    {}
func (SyncEventStop) syncEventMarker()     {}
func (SyncEventProgress) syncEventMarker() {}
