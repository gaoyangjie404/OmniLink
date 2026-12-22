package api

import "time"

// ExitInfo is GET /v1/exit-info: what kind of network an exit IP is on
// (a home line, a phone, an airport's datacenter, ...), so the app can
// say whether the line looks like a real household connection. Node
// empty or DIRECT asks about this computer's own direct exit; a node
// name asks about that node's measured exit (see Region). Anything
// that could not be measured is "unknown" with Error set, never
// guessed: the answer is still HTTP 200, because "we could not tell"
// is the answer, not a failed request. Only an unknown node name is
// an error (not_found).
type ExitInfo struct {
	IP      string `json:"ip"`
	Country string `json:"country"` // ISO 3166 code, e.g. "US"
	City    string `json:"city"`
	Org     string `json:"org"` // network operator, e.g. "China Telecom"
	// Type is one of the Exit* values below.
	Type string `json:"type"`
	// Quality is one of the ExitQuality* values below: how clean the
	// exit looks to services that score IPs.
	Quality string `json:"quality"`
	// Via is ExitViaNode or ExitViaDirect: whose exit this is.
	Via string `json:"via"`
	// CheckedAt is when the classification was measured (a cached
	// answer keeps its original time).
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

// Values of ExitInfo.Type.
const (
	// ExitHome is a residential line (not mobile, not a datacenter).
	ExitHome = "home"
	// ExitMobile is a mobile carrier's network.
	ExitMobile = "mobile"
	// ExitAirport is a node's datacenter exit: the usual airport line.
	ExitAirport = "airport"
	// ExitDatacenter is a datacenter exit reached directly (a VPS, a
	// cloud desktop), not through a node.
	ExitDatacenter = "datacenter"
	// ExitUnknown: the exit could not be classified.
	ExitUnknown = "unknown"
)

// Values of ExitInfo.Quality.
const (
	ExitQualityGood    = "good"    // home or mobile, nothing flagged
	ExitQualityMid     = "mid"     // datacenter/airport: usable, often scored
	ExitQualityBad     = "bad"     // flagged proxy/VPN/Tor or high risk score
	ExitQualityUnknown = "unknown" // not classified
)

// Values of ExitInfo.Via.
const (
	ExitViaNode   = "node"
	ExitViaDirect = "direct"
)

// MemoryInfo is GET /v1/memory: resident memory of this process and,
// when the core is an external engine (Xray, Concord), of the core
// process too. A built-in core (sing-box, mihomo) runs inside this
// process, so CoreBuiltin is true and CoreBytes is absent: its memory
// is already part of AppBytes. CoreBytes is also absent while an
// external core is off or its size could not be read.
type MemoryInfo struct {
	AppBytes    int64  `json:"app_bytes"`
	CoreBytes   *int64 `json:"core_bytes,omitempty"`
	CoreBuiltin bool   `json:"core_builtin"`
	// CoreName is the selected core (sing-box, mihomo, xray, concord).
	CoreName string `json:"core_name"`
}
