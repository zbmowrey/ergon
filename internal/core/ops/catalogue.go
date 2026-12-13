package ops

import "github.com/zbmowrey/ergon/internal/core/domain"

// Kind says whether an operation reads or writes.
type Kind string

// The two kinds.
const (
	KindRead  Kind = "read"
	KindWrite Kind = "write"
)

// Entry is one operation in the catalogue (rule PL-6). The REST routes, the MCP tools, the
// parity test and the refusal suite are driven from this list.
type Entry struct {
	Name     string
	Kind     Kind
	Surfaces []domain.Surface
	Summary  string
}

// The probe's operations (docs/11-roadmap.md section 4.2), deleted in phase 2. The file pair
// is offered on REST only: bytes over 1 MB travel through REST (MCP-14).
const (
	OpProbeWrite    = "probe.write"
	OpProbeRead     = "probe.read"
	OpProbeCount    = "probe.count"
	OpProbeUpload   = "probe.upload"
	OpProbeDownload = "probe.download"
)

// The task core's first operations (W2-11), offered on REST and MCP by W2-12 (the switch).
const (
	OpTaskCreate  = domain.OpTaskCreate
	OpTaskGet     = "task.get"
	OpTaskHistory = "task.history"
	OpEventList   = "event.list"
	// OpTaskCount is the live page's prop and the ticks' working query (W2-12; decision W2-12e).
	OpTaskCount = "task.count"
)

var catalogue = []Entry{ //nolint:gochecknoglobals // the operation catalogue is a read-only table (docs/05); Catalogue() hands out copies
	{
		Name: OpTaskCreate, Kind: KindWrite, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "File one task (T-01) and return it with its id, key and status",
	},
	{
		Name: OpTaskGet, Kind: KindRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read one task by its id or its key",
	},
	{
		Name: OpTaskHistory, Kind: KindRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read a page of one task's events in seq order",
	},
	{
		Name: OpEventList, Kind: KindRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read the events after a seq, in seq order, with no gaps (S-12)",
	},
	{
		Name: OpTaskCount, Kind: KindRead, Surfaces: []domain.Surface{domain.SurfaceUI, domain.SurfaceSystem},
		Summary: "Count the tasks not deleted: the live page's prop and the ticks' query, until flow.summary (phase 5)",
	},
	{
		Name: OpProbeWrite, Kind: KindWrite,
		Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary:  "Store one probe row holding each column type, and signal it (walking skeleton)",
	},
	{
		Name: OpProbeRead, Kind: KindRead,
		Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary:  "Read one probe row (walking skeleton)",
	},
	{
		Name: OpProbeCount, Kind: KindRead,
		Surfaces: []domain.Surface{domain.SurfaceUI, domain.SurfaceSystem},
		Summary:  "Count the probe rows: the live page's prop and the ticks' query (walking skeleton)",
	},
	{
		Name: OpProbeUpload, Kind: KindWrite,
		Surfaces: []domain.Surface{domain.SurfaceAPI},
		Summary:  "Stream one file of up to 25 MB onto a probe row (walking skeleton, check B3)",
	},
	{
		Name: OpProbeDownload, Kind: KindRead,
		Surfaces: []domain.Surface{domain.SurfaceAPI},
		Summary:  "Stream a probe file back (walking skeleton, check B3)",
	},
}

// Catalogue returns every operation the core offers, in a stable order.
func Catalogue() []Entry {
	out := make([]Entry, len(catalogue))
	for i, e := range catalogue {
		e.Surfaces = append([]domain.Surface(nil), e.Surfaces...)
		out[i] = e
	}
	return out
}

func entry(name string) (Entry, bool) {
	for _, e := range catalogue {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}
