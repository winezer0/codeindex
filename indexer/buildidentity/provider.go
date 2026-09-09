package buildidentity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/scope"
)

const (
	assemblyKind    = "assembly"
	compilationKind = "compilation"
)

// ErrIdentityInvalid identifies a malformed or cross-project build identity.
var ErrIdentityInvalid = errors.New("build identity is invalid")

// Request describes the scoped source context used to resolve a build identity.
type Request struct {
	WorkspaceID    string
	RepoPrefix     string
	ProjectID      string
	RepositoryRoot string
	ProjectRoot    string
	Language       string
	FilePath       string
}

// Identity contains explicit build-unit identities for language access boundaries.
type Identity struct {
	AssemblyID          string
	CompilationModuleID string
}

// ResolutionStatus classifies an expected build-identity outcome.
type ResolutionStatus string

const (
	ResolutionResolved    ResolutionStatus = "resolved"
	ResolutionUnavailable ResolutionStatus = "unavailable"
	ResolutionAmbiguous   ResolutionStatus = "ambiguous"
	ResolutionInvalid     ResolutionStatus = "invalid"
)

// Resolution carries a build identity or a non-fatal manifest issue.
type Resolution struct {
	Identity
	FriendAssemblyIDs          []string
	FriendCompilationModuleIDs []string
	Issues                     []Issue
	Status                     ResolutionStatus
	Message                    string
}

// Issue describes a non-fatal build-model gap alongside a resolved identity.
type Issue struct {
	Status  ResolutionStatus
	Message string
}

// Provider resolves build identities without depending on the Indexer package.
type Provider interface {
	ResolveContext(context.Context, Request) (Resolution, error)
}

// CacheResetter clears provider state before a new Phase 0 context is consumed.
type CacheResetter interface {
	Reset()
}

// ProviderFunc adapts an identity function to the Provider interface.
type ProviderFunc func(context.Context, Request) (Identity, error)

// Resolve invokes the adapted provider function.
func (fn ProviderFunc) ResolveContext(ctx context.Context, request Request) (Resolution, error) {
	if fn == nil {
		return Resolution{}, nil
	}
	identity, err := fn(ctx, request)
	if identity == (Identity{}) {
		return Resolution{}, err
	}
	return Resolution{Identity: identity, Status: ResolutionResolved}, err
}

// ResolutionProviderFunc adapts a structured resolution function to Provider.
type ResolutionProviderFunc func(context.Context, Request) (Resolution, error)

// Resolve invokes the structured resolution function.
func (fn ResolutionProviderFunc) ResolveContext(ctx context.Context, request Request) (Resolution, error) {
	if fn == nil {
		return Resolution{}, nil
	}
	return fn(ctx, request)
}

// Normalize trims identity values before they are persisted as node metadata.
func (identity Identity) Normalize() Identity {
	identity.AssemblyID = strings.TrimSpace(identity.AssemblyID)
	identity.CompilationModuleID = strings.TrimSpace(identity.CompilationModuleID)
	return identity
}

// Normalize trims identities and removes duplicate friend grants.
func (resolution Resolution) Normalize() Resolution {
	resolution.Identity = resolution.Identity.Normalize()
	resolution.Message = strings.TrimSpace(resolution.Message)
	resolution.FriendAssemblyIDs = normalizeIdentityList(resolution.FriendAssemblyIDs)
	resolution.FriendCompilationModuleIDs = normalizeIdentityList(resolution.FriendCompilationModuleIDs)
	resolution.Issues = normalizeIssues(resolution.Issues)
	return resolution
}

// ValidateFor verifies status consistency and canonical identity ownership.
func (resolution Resolution) ValidateFor(request Request) error {
	resolution = resolution.Normalize()
	if err := resolution.Identity.ValidateFor(request); err != nil {
		return err
	}
	switch resolution.Status {
	case "":
		if resolution.Identity != (Identity{}) || len(resolution.FriendAssemblyIDs)+len(resolution.FriendCompilationModuleIDs) > 0 {
			return fmt.Errorf("%w: empty status contains identities", ErrIdentityInvalid)
		}
	case ResolutionResolved:
		if resolution.Identity == (Identity{}) {
			return fmt.Errorf("%w: resolved status has no identity", ErrIdentityInvalid)
		}
	case ResolutionUnavailable, ResolutionAmbiguous, ResolutionInvalid:
		if resolution.Identity != (Identity{}) || len(resolution.FriendAssemblyIDs)+len(resolution.FriendCompilationModuleIDs) > 0 {
			return fmt.Errorf("%w: %s status contains identities", ErrIdentityInvalid, resolution.Status)
		}
	default:
		return fmt.Errorf("%w: unknown resolution status %q", ErrIdentityInvalid, resolution.Status)
	}
	for _, identity := range resolution.FriendAssemblyIDs {
		if !validFriendIdentity(request, identity, assemblyKind) {
			return fmt.Errorf("%w: friend assembly=%q", ErrIdentityInvalid, identity)
		}
	}
	for _, identity := range resolution.FriendCompilationModuleIDs {
		if !validFriendIdentity(request, identity, compilationKind) {
			return fmt.Errorf("%w: friend compilation=%q", ErrIdentityInvalid, identity)
		}
	}
	for _, issue := range resolution.Issues {
		if issue.Status != ResolutionUnavailable && issue.Status != ResolutionAmbiguous && issue.Status != ResolutionInvalid {
			return fmt.Errorf("%w: invalid issue status %q", ErrIdentityInvalid, issue.Status)
		}
	}
	return nil
}

func normalizeIssues(values []Issue) []Issue {
	result := make([]Issue, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, issue := range values {
		issue.Message = strings.TrimSpace(issue.Message)
		key := string(issue.Status) + "\x00" + issue.Message
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, issue)
	}
	return result
}

func normalizeIdentityList(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func validFriendIdentity(request Request, identity, kind string) bool {
	prefix := strings.TrimSpace(request.WorkspaceID) + "::" + strings.TrimSpace(request.RepoPrefix) + "::"
	marker := "::" + kind + "::"
	if !strings.HasPrefix(identity, prefix) || strings.Count(identity, marker) != 1 {
		return false
	}
	parts := strings.SplitN(strings.TrimPrefix(identity, prefix), marker, 2)
	return len(parts) == 2 && parts[0] != "" && parts[1] != "" && !strings.Contains(parts[1], "::")
}

// ValidateFor verifies that non-empty identities belong to the requested project and kind.
func (identity Identity) ValidateFor(request Request) error {
	identity = identity.Normalize()
	if identity.AssemblyID != "" {
		expected, err := identityPrefix(request, assemblyKind)
		if err != nil || !validIdentitySuffix(identity.AssemblyID, expected) {
			return fmt.Errorf("%w: assembly=%q", ErrIdentityInvalid, identity.AssemblyID)
		}
	}
	if identity.CompilationModuleID != "" {
		expected, err := identityPrefix(request, compilationKind)
		if err != nil || !validIdentitySuffix(identity.CompilationModuleID, expected) {
			return fmt.Errorf("%w: compilation=%q", ErrIdentityInvalid, identity.CompilationModuleID)
		}
	}
	return nil
}

// validIdentitySuffix checks that an identity has exactly one non-empty name segment.
func validIdentitySuffix(identity, prefix string) bool {
	if !strings.HasPrefix(identity, prefix) {
		return false
	}
	suffix := strings.TrimPrefix(identity, prefix)
	return suffix != "" && !strings.Contains(suffix, "::")
}

// BuildAssemblyID returns a canonical assembly identity.
func BuildAssemblyID(request Request, name string) (string, error) {
	return buildIdentity(request, assemblyKind, name)
}

// BuildCompilationModuleID returns a canonical compilation-module identity.
func BuildCompilationModuleID(request Request, name string) (string, error) {
	return buildIdentity(request, compilationKind, name)
}

// buildIdentity constructs one canonical project-owned build-unit identity.
func buildIdentity(request Request, kind, name string) (string, error) {
	prefix, err := identityPrefix(request, kind)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "::", ":"))
	if name == "" {
		return "", fmt.Errorf("%w: %s name is empty", ErrIdentityInvalid, kind)
	}
	return prefix + name, nil
}

// identityPrefix constructs the validated project and build-kind prefix.
func identityPrefix(request Request, kind string) (string, error) {
	project, err := scope.BuildProjectIdentity(request.WorkspaceID, request.RepoPrefix, request.ProjectID)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrIdentityInvalid, err)
	}
	return project + "::" + kind + "::", nil
}
