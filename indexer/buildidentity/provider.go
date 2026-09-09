package buildidentity

import "strings"

// Request describes the scoped source context used to resolve a build identity.
type Request struct {
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ProjectRoot string
	Language    string
	FilePath    string
}

// Identity contains explicit build-unit identities for language access boundaries.
type Identity struct {
	AssemblyID          string
	CompilationModuleID string
}

// Provider resolves build identities without depending on the Indexer package.
type Provider interface {
	Resolve(Request) (Identity, error)
}

// ProviderFunc adapts a function to the Provider interface.
type ProviderFunc func(Request) (Identity, error)

// Resolve invokes the adapted provider function.
func (fn ProviderFunc) Resolve(request Request) (Identity, error) {
	if fn == nil {
		return Identity{}, nil
	}
	return fn(request)
}

// Normalize trims identity values before they are persisted as node metadata.
func (identity Identity) Normalize() Identity {
	identity.AssemblyID = strings.TrimSpace(identity.AssemblyID)
	identity.CompilationModuleID = strings.TrimSpace(identity.CompilationModuleID)
	return identity
}
