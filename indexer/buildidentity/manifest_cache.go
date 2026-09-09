package buildidentity

import (
	"context"
	"os"
	"path/filepath"
	"sync"
)

// ManifestProvider resolves C# assembly and Kotlin compilation identities from project manifests.
type ManifestProvider struct {
	mu          sync.Mutex
	generation  uint64
	cache       map[string]manifestResolution
	friendCache map[string]friendResolution
	fileCache   map[string]fileResolution
	inflight    map[string]*manifestCall
	friendCalls map[string]*friendCall
	fileCalls   map[string]*fileCall
	readFile    func(string) ([]byte, error)
}

type manifestCall struct {
	done       chan struct{}
	resolution Resolution
	err        error
}

type friendCall struct {
	done       chan struct{}
	identities []string
	err        error
}

type fileCall struct {
	done chan struct{}
	data []byte
	err  error
}

type manifestResolution struct{ resolution Resolution }
type friendResolution struct {
	identities []string
	err        error
}
type fileResolution struct {
	data []byte
	err  error
}

// NewManifestProvider creates a cached manifest-backed build identity provider.
func NewManifestProvider() *ManifestProvider {
	return &ManifestProvider{
		cache:       make(map[string]manifestResolution),
		friendCache: make(map[string]friendResolution),
		fileCache:   make(map[string]fileResolution),
		inflight:    make(map[string]*manifestCall),
		friendCalls: make(map[string]*friendCall),
		fileCalls:   make(map[string]*fileCall),
		readFile:    os.ReadFile,
	}
}

// Reset discards identities cached for a previous Phase 0 project snapshot.
func (provider *ManifestProvider) Reset() {
	if provider == nil {
		return
	}
	provider.mu.Lock()
	provider.generation++
	provider.cache = make(map[string]manifestResolution)
	provider.friendCache = make(map[string]friendResolution)
	provider.fileCache = make(map[string]fileResolution)
	provider.inflight = make(map[string]*manifestCall)
	provider.friendCalls = make(map[string]*friendCall)
	provider.fileCalls = make(map[string]*fileCall)
	provider.mu.Unlock()
}

// Resolve reads a manifest using a background context.
func (provider *ManifestProvider) Resolve(request Request) (Resolution, error) {
	return provider.ResolveContext(context.Background(), request)
}

// ResolveContext reads the supported manifest and coalesces identical concurrent requests.
func (provider *ManifestProvider) ResolveContext(ctx context.Context, request Request) (Resolution, error) {
	if provider == nil || request.ProjectRoot == "" {
		return Resolution{}, nil
	}
	if ctx == nil {
		return Resolution{}, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return Resolution{}, err
	}
	key := manifestCacheKey(request)
	provider.mu.Lock()
	if resolution, ok := provider.cache[key]; ok {
		provider.mu.Unlock()
		return resolution.resolution, nil
	}
	if call, ok := provider.inflight[key]; ok {
		provider.mu.Unlock()
		select {
		case <-ctx.Done():
			return Resolution{}, ctx.Err()
		case <-call.done:
			return call.resolution, call.err
		}
	}
	generation := provider.generation
	call := &manifestCall{done: make(chan struct{})}
	provider.inflight[key] = call
	provider.mu.Unlock()

	resolution := provider.resolveUncached(ctx, request, generation)
	resultErr := ctx.Err()
	provider.mu.Lock()
	if resultErr == nil && provider.generation == generation {
		provider.cache[key] = manifestResolution{resolution: resolution}
	}
	if resultErr != nil {
		resolution = Resolution{}
	}
	call.resolution, call.err = resolution, resultErr
	if provider.inflight[key] == call {
		delete(provider.inflight, key)
	}
	close(call.done)
	provider.mu.Unlock()
	return resolution, resultErr
}

func (provider *ManifestProvider) resolveUncached(ctx context.Context, request Request, generation uint64) Resolution {
	identity, err := provider.resolveManifestIdentity(request, generation)
	resolution := manifestOutcome(identity, err)
	if ctx.Err() != nil || resolution.Status != ResolutionResolved {
		return resolution
	}
	friends, friendErr := provider.resolveCSharpFriendsCached(ctx, request, resolution.AssemblyID, generation)
	if friendErr != nil {
		resolution.Issues = append(resolution.Issues, issueFromError(friendErr))
	} else {
		resolution.FriendAssemblyIDs = friends
	}
	compilationFriends, compilationErr := provider.resolveKotlinFriendsCached(ctx, request, resolution.CompilationModuleID, generation)
	if compilationErr != nil {
		resolution.Issues = append(resolution.Issues, issueFromError(compilationErr))
	} else {
		resolution.FriendCompilationModuleIDs = compilationFriends
	}
	return resolution
}

func (provider *ManifestProvider) resolveCSharpFriendsCached(ctx context.Context, request Request, assemblyID string, generation uint64) ([]string, error) {
	if assemblyID == "" {
		return nil, nil
	}
	return provider.resolveFriendsCached(ctx, "csharp\x00"+assemblyID, generation, func() ([]string, error) {
		return resolveCSharpFriends(request, func(path string) ([]byte, error) { return provider.readManifestAt(generation, path) })
	})
}

func (provider *ManifestProvider) resolveKotlinFriendsCached(ctx context.Context, request Request, compilationID string, generation uint64) ([]string, error) {
	if compilationID == "" {
		return nil, nil
	}
	return provider.resolveFriendsCached(ctx, "kotlin\x00"+compilationID, generation, func() ([]string, error) {
		return resolveKotlinFriends(request, compilationID, func(path string) ([]byte, error) { return provider.readManifestAt(generation, path) })
	})
}

func (provider *ManifestProvider) resolveFriendsCached(ctx context.Context, key string, generation uint64, resolve func() ([]string, error)) ([]string, error) {
	provider.mu.Lock()
	if cached, ok := provider.friendCache[key]; ok {
		provider.mu.Unlock()
		return append([]string(nil), cached.identities...), cached.err
	}
	if call, ok := provider.friendCalls[key]; ok {
		provider.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-call.done:
			return append([]string(nil), call.identities...), call.err
		}
	}
	call := &friendCall{done: make(chan struct{})}
	provider.friendCalls[key] = call
	provider.mu.Unlock()

	identities, err := resolve()
	provider.mu.Lock()
	if provider.generation == generation {
		provider.friendCache[key] = friendResolution{identities: append([]string(nil), identities...), err: err}
	}
	call.identities, call.err = append([]string(nil), identities...), err
	if provider.friendCalls[key] == call {
		delete(provider.friendCalls, key)
	}
	close(call.done)
	provider.mu.Unlock()
	return identities, err
}

func (provider *ManifestProvider) readManifest(path string) ([]byte, error) {
	provider.mu.Lock()
	generation := provider.generation
	provider.mu.Unlock()
	return provider.readManifestAt(generation, path)
}

func (provider *ManifestProvider) readManifestAt(generation uint64, path string) ([]byte, error) {
	path = filepath.Clean(path)
	provider.mu.Lock()
	if cached, ok := provider.fileCache[path]; ok {
		provider.mu.Unlock()
		return append([]byte(nil), cached.data...), cached.err
	}
	if call, ok := provider.fileCalls[path]; ok {
		provider.mu.Unlock()
		<-call.done
		return append([]byte(nil), call.data...), call.err
	}
	call := &fileCall{done: make(chan struct{})}
	provider.fileCalls[path] = call
	provider.mu.Unlock()

	readFile := provider.readFile
	if readFile == nil {
		readFile = os.ReadFile
	}
	data, err := readFile(path)
	provider.mu.Lock()
	if provider.generation == generation {
		provider.fileCache[path] = fileResolution{data: append([]byte(nil), data...), err: err}
	}
	call.data, call.err = append([]byte(nil), data...), err
	if provider.fileCalls[path] == call {
		delete(provider.fileCalls, path)
	}
	close(call.done)
	provider.mu.Unlock()
	return data, err
}
