package server

type serverSuccessResponse[T any] struct {
	OK      bool           `json:"ok"`
	Data    T              `json:"data,omitempty"`
	Error   string         `json:"error,omitempty"`
	Message string         `json:"message,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

type serverErrorResponse struct {
	OK      bool           `json:"ok"`
	Error   string         `json:"error"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type debugConfigResponse struct {
	Mode               string                 `json:"mode"`
	Port               int                    `json:"port"`
	Address            string                 `json:"address"`
	Title              string                 `json:"title"`
	Token              string                 `json:"token"`
	SecretKey          string                 `json:"secret_key"`
	InstallationSecret string                 `json:"installation_secret"`
	EncryptionKey      string                 `json:"encryption_key"`
	SSL                debugConfigSSLResponse `json:"ssl"`
	Debug              bool                   `json:"debug"`
}

type debugConfigSSLResponse struct {
	Enabled bool `json:"enabled"`
}

type debugRouteItem struct {
	Method string `json:"method"`
	Route  string `json:"route"`
}

type debugRoutesData struct {
	Count  int              `json:"count"`
	Routes []debugRouteItem `json:"routes"`
}

type debugMemoryData struct {
	AllocMB      uint64 `json:"alloc_mb"`
	TotalAllocMB uint64 `json:"total_alloc_mb"`
	SysMB        uint64 `json:"sys_mb"`
	NumGC        uint32 `json:"num_gc"`
	HeapObjects  uint64 `json:"heap_objects"`
	Goroutines   int    `json:"goroutines"`
}

type debugCacheData struct {
	Enabled    *bool   `json:"enabled,omitempty"`
	Hits       *int64  `json:"hits,omitempty"`
	Misses     *int64  `json:"misses,omitempty"`
	Evictions  *int64  `json:"evictions,omitempty"`
	Keys       *int64  `json:"keys,omitempty"`
	MemoryUsed *int64  `json:"memory_used,omitempty"`
	Connected  *bool   `json:"connected,omitempty"`
	Backend    *string `json:"backend,omitempty"`
}

type debugDatabaseData struct {
	Enabled           *bool  `json:"enabled,omitempty"`
	OpenConnections   *int   `json:"open_connections,omitempty"`
	InUse             *int   `json:"in_use,omitempty"`
	Idle              *int   `json:"idle,omitempty"`
	WaitCount         *int64 `json:"wait_count,omitempty"`
	WaitDurationMS    *int64 `json:"wait_duration_ms,omitempty"`
	MaxIdleClosed     *int64 `json:"max_idle_closed,omitempty"`
	MaxLifetimeClosed *int64 `json:"max_lifetime_closed,omitempty"`
}

type torVanityStatusResponse struct {
	State          string   `json:"state"`
	Prefix         string   `json:"prefix"`
	Workers        int      `json:"workers"`
	Attempts       int64    `json:"attempts"`
	Rate           float64  `json:"rate"`
	ElapsedSeconds float64  `json:"elapsed_seconds"`
	Candidates     []string `json:"candidates"`
}

type torStatusData struct {
	Running            bool                    `json:"running"`
	Version            string                  `json:"version"`
	BootstrapPercent   int                     `json:"bootstrap_percent"`
	CircuitEstablished bool                    `json:"circuit_established"`
	Vanity             torVanityStatusResponse `json:"vanity"`
	PID                *int                    `json:"pid,omitempty"`
	OnionAddress       *string                 `json:"onion_address,omitempty"`
}

type torValidationErrorResponse struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type torValidationData struct {
	Valid  bool                         `json:"valid"`
	Errors []torValidationErrorResponse `json:"errors"`
}

type torRestartData struct {
	Restarted    bool   `json:"restarted"`
	OnionAddress string `json:"onion_address"`
}

type torRegenerateData struct {
	OnionAddress    string `json:"onion_address"`
	PreviousAddress string `json:"previous_address"`
}

type torVanityStartData struct {
	State   string `json:"state"`
	Prefix  string `json:"prefix"`
	Workers int    `json:"workers"`
}

type torVanityStopData struct {
	Stopped    bool     `json:"stopped"`
	Candidates []string `json:"candidates"`
}

type torAddressData struct {
	OnionAddress string `json:"onion_address"`
}

type grafanaDashboardResponse struct {
	Annotations          grafanaAnnotationsResponse `json:"annotations"`
	Editable             bool                       `json:"editable"`
	FiscalYearStartMonth int                        `json:"fiscalYearStartMonth"`
	GraphTooltip         int                        `json:"graphTooltip"`
	Links                []any                      `json:"links"`
	Panels               []grafanaPanel             `json:"panels"`
	Refresh              string                     `json:"refresh"`
	SchemaVersion        int                        `json:"schemaVersion"`
	Tags                 []string                   `json:"tags"`
	Templating           grafanaTemplatingResponse  `json:"templating"`
	Time                 grafanaTimeResponse        `json:"time"`
	Timepicker           struct{}                   `json:"timepicker"`
	Timezone             string                     `json:"timezone"`
	Title                string                     `json:"title"`
	UID                  string                     `json:"uid"`
	Version              int                        `json:"version"`
	WeekStart            string                     `json:"weekStart"`
}

type grafanaAnnotationsResponse struct {
	List []any `json:"list"`
}

type grafanaTemplatingResponse struct {
	List []grafanaTemplateVariableResponse `json:"list"`
}

type grafanaTemplateVariableResponse struct {
	Current     map[string]any `json:"current"`
	Hide        int            `json:"hide"`
	IncludeAll  bool           `json:"includeAll"`
	Label       string         `json:"label"`
	Multi       bool           `json:"multi"`
	Name        string         `json:"name"`
	Options     []any          `json:"options"`
	Query       string         `json:"query"`
	QueryValue  string         `json:"queryValue"`
	Refresh     int            `json:"refresh"`
	Regex       string         `json:"regex"`
	SkipURLSync bool           `json:"skipUrlSync"`
	Type        string         `json:"type"`
}

type grafanaTimeResponse struct {
	From string `json:"from"`
	To   string `json:"to"`
}
