// Package model defines contract facts shared by separser and resolver.
package contractmodel

import (
	"net/url"
	"strings"
	"sync"

	"github.com/winezer0/parser/graphrelations"
)

// ContractType represents a contract protocol or resource type.
type ContractType string

const (
	ContractHTTP       ContractType = "http"
	ContractGRPC       ContractType = "grpc"
	ContractThrift     ContractType = "thrift"
	ContractGraphQL    ContractType = "graphql"
	ContractTopic      ContractType = "topic"
	ContractWS         ContractType = "ws"
	ContractEnv        ContractType = "env"
	ContractOpenAPI    ContractType = "openapi"
	ContractDependency ContractType = "dependency"
	ContractDI         ContractType = "di"
)

// Role represents the role of a contract in a call relationship.
type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

// Contract describes a local or cross-file contract fact.
type Contract struct {
	ID          string         `json:"id"`
	NodeID      string         `json:"node_id,omitempty"`
	QualName    string         `json:"qual_name,omitempty"`
	Type        ContractType   `json:"type"`
	Role        Role           `json:"role"`
	SymbolID    string         `json:"symbol_id"`
	FilePath    string         `json:"file_path"`
	Language    string         `json:"language,omitempty"`
	Column      int            `json:"column,omitempty"`
	Line        int            `json:"line"`
	RepoPrefix  string         `json:"repo_prefix,omitempty"`
	WorkspaceID string         `json:"workspace_id,omitempty"`
	ProjectID   string         `json:"project_id,omitempty"`
	PkgName     string         `json:"pkg_name,omitempty"`
	Meta        map[string]any `json:"meta,omitempty"`
	Origin      string         `json:"origin,omitempty"`
}

// EffectiveWorkspace returns the workspace boundary used for contract matching.
func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

// EffectiveProject returns the project boundary used for contract matching.
func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.PkgName
}

// MakeContractID generates a canonical contract identity independent of graph node IDs.
func MakeContractID(source ContractType, name, method, typeName, pkg string) string {
	if source == ContractHTTP {
		if index := strings.IndexByte(name, ' '); index >= 0 {
			name = name[index+1:]
		}
		return graphrelations.BuildContractID(string(source), method, name)
	}
	parts := []string{string(source)}
	switch source {
	case ContractDependency:
		parts = append(parts, pkg, name)
	case ContractGRPC, ContractThrift:
		parts = append(parts, typeName, method)
	case ContractGraphQL:
		parts = append(parts, typeName, name)
	default:
		parts = append(parts, name)
	}
	filtered := parts[:0]
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			filtered = append(filtered, strings.TrimSpace(part))
		}
	}
	return strings.Join(filtered, "::")
}

// MakeHTTPContractID returns the HTTP contract ID, canonical path, and path parameter names.
func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	canonicalPath, paramNames = graphrelations.NormalizeRoutePath(rawPath)
	contractID = graphrelations.BuildContractID("http", method, canonicalPath)
	return
}

// MakeHTTPConsumerContractID preserves the host of a statically known absolute URL.
// Provider route IDs remain path-based; the host is carried in metadata and only
// external consumers include it in their identity to avoid collapsing different targets.
func MakeHTTPConsumerContractID(method, rawURL string) (contractID, canonicalPath, host string, external bool, paramNames []string) {
	rawPath := rawURL
	if parsed, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && isHTTPURL(parsed) {
		external = true
		host = strings.ToLower(parsed.Host)
		rawPath = parsed.Path
		if rawPath == "" {
			rawPath = "/"
		}
	}
	contractID, canonicalPath, paramNames = MakeHTTPContractID(method, rawPath)
	if external {
		contractID = BuildHTTPConsumerContractID(method, canonicalPath, host)
	}
	return
}

// BuildHTTPConsumerContractID builds the identity for a consumer URL after its path is normalized.
func BuildHTTPConsumerContractID(method, canonicalPath, host string) string {
	if strings.TrimSpace(host) == "" {
		return graphrelations.BuildContractID("http", method, canonicalPath)
	}
	return graphrelations.BuildContractID("external", strings.ToUpper(method), strings.ToLower(strings.TrimSpace(host))+"::"+canonicalPath)
}

func isHTTPURL(parsed *url.URL) bool {
	if parsed == nil || parsed.Host == "" {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return scheme == "http" || scheme == "https"
}

// Registry holds the set of contracts needed by the current resolver round.
type Registry struct {
	mu   sync.RWMutex
	byID map[string][]Contract
}

// NewRegistry creates an empty contract registry.
func NewRegistry() *Registry {
	return &Registry{byID: make(map[string][]Contract)}
}

// Add adds a single contract.
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[c.ID] = append(r.byID[c.ID], c)
}

// All returns a copy of all contracts.
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Contract
	for _, list := range r.byID {
		out = append(out, list...)
	}
	return cloneContracts(out)
}

// ByFile returns the list of contracts for the specified file.
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Contract
	for _, list := range r.byID {
		for _, c := range list {
			if c.FilePath == filePath {
				out = append(out, c)
			}
		}
	}
	return out
}

// ReplaceByID replaces the contract list under the specified canonical ID.
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Contract, 0, len(list))
	for _, c := range list {
		c.ID = id
		out = append(out, c)
	}
	r.byID[id] = out
}

// ReplaceInstance updates one concrete contract while preserving peers with the same canonical ID.
func (r *Registry) ReplaceInstance(originalID string, contract Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	peers := r.byID[originalID]
	kept := peers[:0]
	for _, peer := range peers {
		if peer.NodeID != contract.NodeID {
			kept = append(kept, peer)
		}
	}
	if len(kept) == 0 {
		delete(r.byID, originalID)
	} else {
		r.byID[originalID] = kept
	}
	r.byID[contract.ID] = append(r.byID[contract.ID], contract)
}
func cloneContracts(src []Contract) []Contract {
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}
