// Package url provides utilities for Matricula Online URL manipulation and
// handling. It encodes the structures and semantics, so that other components
// can securely work with user-provided URLs.
//
// Example:
//
//	import "github.com/lsg551/matricula-online/url"
//	u, err := url.New("https://data.matricula-online.eu/en/deutschland/eichstaett/batzhausen/1-01/?pg=1")
//
// An error will be returned if the URL is not valid. If no error is returned,
// the URL can be safely used to scrape specific resources from Matricula
// Online.
//
// The following method can be used to determine the type of resource the URL
// points to:
//
//	u.Resource()
//
// which returns a [UrlResource] constant.
//
// The specific resource information can be extracted using:
//
//	u.Parts()
//
// which returns a [UrlParts] instance, with fields potentially beeing nil if the
// resource level is lower than the highest supported level.
//
// # Matricula Online URL Structure
//
// Package [matricula] provides scraping utilities for very specific resources
// of Matricula Online. Each resource has its own URL structure, which need to
// be properly identified and parsed. Hence, only a small required subset of
// all possible URL hierarchies is supported.
//
// The two main resource types are:
//  1. The "homepage" of a parish, listing all available church registers.
//  2. A specific church register, optionally with a page number.
//
// Other resource types (such as the search page or the actual URL pointing to
// an image on the server) do not need to be represented in this package,
// because these are not user-specified resource URLs.
//
// (1) Parish:
//
//	"https://data.matricula-online.eu/en/slovenia/maribor/apace/"
//	"https://data.matricula-online.eu/<locale>/<country>/<diocese>/<parish>/"
//
// Where <locale> seems to be an ISO 639-1 language code, e.g. "en", <diocese>
// is an arbitrary string identifier for the diocese (or broader region in some
// cases) and <parish> is an arbitrary string identifier for the parish (or
// archive in some cases).
//
// (2) Church Register:
//
//	"https://data.matricula-online.eu/en/slovenia/maribor/apace/00001/?pg=2"
//	"https://data.matricula-online.eu/<locale>/<country>/<diocese>/<parish>/<register>/?pg=<page>"
//
// Church registers live within the hierarchy of their parishes and are
// uniquely identified by an additional path segment <register> that denotes
// the specific church register. The optional URL parameter `pg` denotes the
// page number within the church register that is displayed in the web UI.
// Note that this page number is mostly unnecessary for scraping.
package url
