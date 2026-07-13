package concurrency

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// addMethodNode / addTypeNode / addFieldNode / addEdge are tiny
// builders so each test case can pin exactly which nodes and edges
// exist. The classifier is graph-only, so a hand-built graph is the
// right fixture — no parser in the loop.
func addNode(g *graph_memory.Graph, id string, kind basetypes.NodeKind, meta map[string]any) {
	g.AddNode(&basetypes.Node{ID: id, Kind: kind, Name: shortName(id), FilePath: "x.go", Meta: meta})
}

func shortName(id string) string {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '.' || id[i] == ':' {
			return id[i+1:]
		}
	}
	return id
}

func addCEdge(g *graph_memory.Graph, from, to string, kind basetypes.EdgeKind, meta map[string]any) {
	g.AddEdge(&basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: "x.go", Origin: basetypes.OriginASTResolved, Meta: meta})
}

func TestIsLockTypeName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"go mutex", "sync.Mutex", true},
		{"go rwmutex", "sync.RWMutex", true},
		{"go pointer mutex", "*sync.Mutex", true},
		{"go embedded mutex", "Mutex", true},
		{"rust mutex generic", "Mutex<State>", true},
		{"rust qualified rwlock", "std::sync::RwLock<Data>", true},
		{"rust ref mutex", "&Mutex<u32>", true},
		{"java reentrant lock", "ReentrantLock", true},
		{"java qualified rwlock", "java.util.concurrent.locks.ReentrantReadWriteLock", true},
		{"java lock iface", "Lock", true},
		{"csharp semaphoreslim", "SemaphoreSlim", true},
		{"csharp rwlockslim", "ReaderWriterLockSlim", true},
		{"plain int not a lock", "int", false},
		{"string not a lock", "string", false},
		{"map not a lock", "map[string]int", false},
		{"empty", "", false},
		{"unrelated struct", "bytes.Buffer", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isLockTypeName(tc.in); got != tc.want {
				t.Errorf("isLockTypeName(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// TestClassifyConcurrency_SyncGuarded 表驱动验证：持有互斥锁类型上的方法标记为 sync_guarded，
// 无锁类型上的方法不标记。
func TestClassifyConcurrency_SyncGuarded(t *testing.T) {
	cases := []struct {
		name      string
		fieldType string // declared type of the receiver type's single field
		fieldKind basetypes.NodeKind
		want      bool
	}{
		{"go mutex field", "sync.Mutex", basetypes.KindField, true},
		{"go rwmutex field", "sync.RWMutex", basetypes.KindField, true},
		{"go embedded mutex", "Mutex", basetypes.KindField, true},
		{"rust mutex field", "Mutex<State>", basetypes.KindField, true},
		{"java reentrant lock field", "ReentrantLock", basetypes.KindField, true},
		{"lock-free int field", "int", basetypes.KindField, false},
		{"lock-free string field", "string", basetypes.KindField, false},
		// A class property modelled as KindVariable (TS / PHP) is not
		// a KindField, so it must not be picked up — sync_guarded is
		// honestly not reported for those languages.
		{"variable-modelled property ignored", "Mutex", basetypes.KindVariable, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := graph_memory.New()
			addNode(g, "p.go::Store", basetypes.KindType, nil)
			addNode(g, "p.go::Store.Get", basetypes.KindMethod, nil)
			addCEdge(g, "p.go::Store.Get", "p.go::Store", basetypes.EdgeMemberOf, nil)
			addNode(g, "p.go::Store.f", tc.fieldKind, map[string]any{"field_type": tc.fieldType})
			addCEdge(g, "p.go::Store.f", "p.go::Store", basetypes.EdgeMemberOf, nil)

			ann := ClassifyConcurrency(g, "p.go::Store.Get")
			if ann.SyncGuarded != tc.want {
				t.Errorf("SyncGuarded = %v, want %v", ann.SyncGuarded, tc.want)
			}
			if tc.want && ann.SyncGuardedWhy == "" {
				t.Error("SyncGuarded true but SyncGuardedWhy is empty")
			}
			if !tc.want && ann.SyncGuardedWhy != "" {
				t.Errorf("SyncGuarded false but SyncGuardedWhy = %q", ann.SyncGuardedWhy)
			}
		})
	}
}

// TestClassifyConcurrency_PlainFunctionNeverGuarded 确认普通函数（无接收者类型）永远不会被标记为 sync_guarded。
func TestClassifyConcurrency_PlainFunctionNeverGuarded(t *testing.T) {
	g := graph_memory.New()
	addNode(g, "p.go::doWork", basetypes.KindFunction, nil)
	ann := ClassifyConcurrency(g, "p.go::doWork")
	if ann.SyncGuarded {
		t.Error("a plain function must not be sync_guarded")
	}
}

// TestClassifyConcurrency_CrossConcurrent 验证作为 EdgeSpawns 边目标的符号被标记为 cross_concurrent，
// 而普通调用的符号不被标记。
func TestClassifyConcurrency_CrossConcurrent(t *testing.T) {
	cases := []struct {
		name      string
		spawnMode string // "" means no spawn edge — plain call
		spawned   bool
		want      bool
		wantWord  string // substring expected in the explanation
	}{
		{"goroutine spawn", "goroutine", true, true, "goroutine"},
		{"async spawn", "async", true, true, "async"},
		{"promise spawn", "promise", true, true, "promise"},
		{"worker pool spawn", "worker_pool", true, true, "worker pool"},
		{"spawn without mode meta", "", true, true, "spawned"},
		{"plain call only", "", false, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := graph_memory.New()
			addNode(g, "p.go::Caller", basetypes.KindFunction, nil)
			addNode(g, "p.go::Target", basetypes.KindFunction, nil)
			// A plain call edge is always present; it must never on
			// its own make the target cross_concurrent.
			addCEdge(g, "p.go::Caller", "p.go::Target", basetypes.EdgeCalls, nil)
			if tc.spawned {
				var meta map[string]any
				if tc.spawnMode != "" {
					meta = map[string]any{"mode": tc.spawnMode}
				}
				addCEdge(g, "p.go::Caller", "p.go::Target", basetypes.EdgeSpawns, meta)
			}
			ann := ClassifyConcurrency(g, "p.go::Target")
			if ann.CrossConcurrent != tc.want {
				t.Errorf("CrossConcurrent = %v, want %v", ann.CrossConcurrent, tc.want)
			}
			if tc.want {
				if ann.CrossConcurrentWhy == "" {
					t.Error("CrossConcurrent true but explanation empty")
				}
				if tc.wantWord != "" && !contains(ann.CrossConcurrentWhy, tc.wantWord) {
					t.Errorf("explanation %q missing %q", ann.CrossConcurrentWhy, tc.wantWord)
				}
			} else if ann.CrossConcurrentWhy != "" {
				t.Errorf("CrossConcurrent false but explanation = %q", ann.CrossConcurrentWhy)
			}
		})
	}
}

// TestClassifyConcurrency_ClosureInheritsReceiverType 验证方法内部产生的闭包解析为方法的接收者类型，
// 因此在持有互斥锁类型上由 goroutine 启动的闭包被标记为 sync_guarded。
func TestClassifyConcurrency_ClosureInheritsReceiverType(t *testing.T) {
	g := graph_memory.New()
	addNode(g, "p.go::Store", basetypes.KindType, nil)
	addNode(g, "p.go::Store.mu", basetypes.KindField, map[string]any{"field_type": "sync.Mutex"})
	addCEdge(g, "p.go::Store.mu", "p.go::Store", basetypes.EdgeMemberOf, nil)
	addNode(g, "p.go::Store.Run", basetypes.KindMethod, nil)
	addCEdge(g, "p.go::Store.Run", "p.go::Store", basetypes.EdgeMemberOf, nil)
	// Closure defined inside the method; member_of points at the method.
	addNode(g, "p.go::Store.Run#closure@10", basetypes.KindClosure, nil)
	addCEdge(g, "p.go::Store.Run#closure@10", "p.go::Store.Run", basetypes.EdgeMemberOf, nil)
	// The method launches the closure as a goroutine.
	addCEdge(g, "p.go::Store.Run", "p.go::Store.Run#closure@10", basetypes.EdgeSpawns,
		map[string]any{"mode": "goroutine"})

	ann := ClassifyConcurrency(g, "p.go::Store.Run#closure@10")
	if !ann.SyncGuarded {
		t.Error("closure on a mutex-holding receiver type must be sync_guarded")
	}
	if !ann.CrossConcurrent {
		t.Error("goroutine-launched closure must be cross_concurrent")
	}
}

// TestClassifyConcurrency_BothFlags 确认两个标志是独立的——在互斥锁类型上由 goroutine 启动的方法同时携带两者。
func TestClassifyConcurrency_BothFlags(t *testing.T) {
	g := graph_memory.New()
	addNode(g, "p.go::Cache", basetypes.KindType, nil)
	addNode(g, "p.go::Cache.lock", basetypes.KindField, map[string]any{"field_type": "sync.RWMutex"})
	addCEdge(g, "p.go::Cache.lock", "p.go::Cache", basetypes.EdgeMemberOf, nil)
	addNode(g, "p.go::Cache.refresh", basetypes.KindMethod, nil)
	addCEdge(g, "p.go::Cache.refresh", "p.go::Cache", basetypes.EdgeMemberOf, nil)
	addNode(g, "p.go::Manager.Start", basetypes.KindMethod, nil)
	addCEdge(g, "p.go::Manager.Start", "p.go::Cache.refresh", basetypes.EdgeSpawns,
		map[string]any{"mode": "goroutine"})

	ann := ClassifyConcurrency(g, "p.go::Cache.refresh")
	if !ann.SyncGuarded || !ann.CrossConcurrent {
		t.Errorf("expected both flags set, got sync_guarded=%v cross_concurrent=%v",
			ann.SyncGuarded, ann.CrossConcurrent)
	}
	if !ann.Any() {
		t.Error("Any() must be true when flags are set")
	}
}

// TestClassifyConcurrency_MissingNode 对于未知节点返回零值注解，nil 读取器也被容忍。
func TestClassifyConcurrency_MissingNode(t *testing.T) {
	g := graph_memory.New()
	if ann := ClassifyConcurrency(g, "p.go::nope"); ann.Any() {
		t.Error("unknown node must yield a zero-value annotation")
	}
	if ann := ClassifyConcurrency(nil, "p.go::nope"); ann.Any() {
		t.Error("nil reader must yield a zero-value annotation")
	}
}

func contains(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
