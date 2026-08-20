// Package enrichment 定义外部数据源产生的代码补充信息及其可选存储契约。
package graphsidecar

// Churn 是节点的代码变更频率信息。
type Churn struct {
	NodeID       string
	ScopeID      string
	RepoPrefix   string
	CommitCount  int
	AgeDays      int
	ChurnRate    float64
	LastAuthor   string
	LastCommitAt string
	HeadSHA      string
	Branch       string
	ComputedAt   string
}

// Coverage 是节点的测试覆盖信息。
type Coverage struct {
	NodeID      string
	ScopeID     string
	RepoPrefix  string
	CoveragePct float64
	NumStmt     int
	Hit         int
}

// Release 是文件首次出现的发布版本信息。
type Release struct {
	NodeID     string
	ScopeID    string
	RepoPrefix string
	AddedIn    string
}

// Blame 是节点最近一次提交的归属信息。
type Blame struct {
	NodeID     string
	ScopeID    string
	RepoPrefix string
	Commit     string
	Email      string
	Timestamp  int64
}

// ChurnWriter 定义 churn 数据写入和删除能力。
type ChurnWriter interface {
	BulkSetChurn(scopeID string, rows []Churn) error
	DeleteChurn(scopeID string, nodeIDs []string) error
}

// ChurnReader 定义按仓库读取 churn 数据的能力。
type ChurnReader interface {
	ChurnRows(scopeID string) []Churn
}

// CoverageWriter 定义 coverage 数据写入和删除能力。
type CoverageWriter interface {
	BulkSetCoverage(scopeID string, rows []Coverage) error
	DeleteCoverage(scopeID string, nodeIDs []string) error
}

// CoverageReader 定义按仓库读取 coverage 数据的能力。
type CoverageReader interface {
	CoverageRows(scopeID string) []Coverage
}

// ReleaseWriter 定义 release 数据写入和删除能力。
type ReleaseWriter interface {
	BulkSetReleases(scopeID string, rows []Release) error
	DeleteReleases(scopeID string, nodeIDs []string) error
}

// ReleaseReader 定义按仓库读取 release 数据的能力。
type ReleaseReader interface {
	ReleaseRows(scopeID string) []Release
}

// BlameWriter 定义 blame 数据写入和删除能力。
type BlameWriter interface {
	BulkSetBlame(scopeID string, rows []Blame) error
	DeleteBlame(scopeID string, nodeIDs []string) error
}

// BlameReader 定义按仓库读取 blame 数据的能力。
type BlameReader interface {
	BlameRows(scopeID string) []Blame
}
