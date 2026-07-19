// Package resolver3 — concurrency safety annotation module.
package resolver3

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// 并发安全自动识别模块，
// 核心作用：基于已构建好的代码关系图，自动分析代码节点的并发特征、识别锁保护、异步跨线程 / 协程执行场景，
// 输出标准化并发注解，服务于代码导航、调用链分析、变更风险评估、并发安全检测等上层能力。

// ConcurrencyAnnotation 并发特性注解
// 用于标记代码符号两项轻量、高参考价值的并发相关特征，常配合代码导航查询返回调用方信息使用。
// 两个布尔标识默认均为 false；对应原因字段仅在标识为 true 时才填充内容。
// 空值结构体可直接挂载到数据中，接口返回时也可按需省略字段，精简报文。
type ConcurrencyAnnotation struct {
	// SyncGuarded 标识当前符号是否受同步锁保护
	// 适用场景：方法、依附于方法所属类型的闭包，且其接收者/父类型包含锁字段。
	// 常见锁类型：Go sync.Mutex/sync.RWMutex、Rust Mutex/RwLock、Java ReentrantLock、C# SemaphoreSlim。
	// 从这类带锁类型内部发起的调用，默认处于锁保护范围内，用于判断代码修改是否具备并发安全性。
	SyncGuarded    bool   `json:"sync_guarded,omitempty"`
	SyncGuardedWhy string `json:"sync_guarded_why,omitempty"`

	// CrossConcurrent 标识当前符号是否跨并发边界执行
	// 判定依据：存在 EdgeSpawns 衍生/拉起关系边。
	// 对应语言场景：Go go协程、JS/TS 异步Promise/Worker、Python 线程/异步函数、Rust 新建线程等。
	// 该符号内部所有调用，都会运行在与原代码不同的协程/线程中。
	CrossConcurrent    bool   `json:"cross_concurrent,omitempty"`
	CrossConcurrentWhy string `json:"cross_concurrent_why,omitempty"`
}

// Any 判断是否存在任意一项并发标记为启用状态
// 调用方可通过该方法判断当前注解是否有有效内容，以此决定是否挂载、序列化该结构体
func (c ConcurrencyAnnotation) Any() bool {
	return c.SyncGuarded || c.CrossConcurrent
}

// ClassifyConcurrency 解析并生成代码节点的并发安全注解
// 该方法基于统一的 Reader 接口实现，可原生适配基础代码图、会话临时视图，无需改动；
// 不依赖代码解析器，完全复用已有提取器产出的底层数据：
//
// 1. EdgeMemberOf：关联方法/字段/闭包与其所属父类型、外层函数
// 2. EdgeSpawns：关联调用方与被异步拉起的函数/闭包（协程、异步任务、Promise、线程池等）
// 3. 字段节点通过 Meta[basetypes.MetaFieldType] 存储原始声明类型文本
//
// 语言支持说明：
//   - sync_guarded（锁保护标记）：依赖带类型信息的字段节点。
//     Go、Rust、Java、C# 会生成字段节点并填充字段类型，可正常检测接收者类型所持有的锁；
//     TypeScript、PHP 将类属性视为普通变量、无字段类型信息；Python 不会把实例属性生成为独立节点。
//     以上三类语言不会生成该标记，保持默认 false，不做猜测推断。
//   - cross_concurrent（跨并发边界标记）：仅依赖 EdgeSpawns 关系边，
//     所有能产出该类边的语言均可支持：Go 全量支持；TS、Python、Rust、Kotlin、C# 支持已识别的异步拉起场景。
//
// 规则：节点不存在/查询不到时，直接返回空值注解
func ClassifyConcurrency(r graph_store.Reader, nodeID string) ConcurrencyAnnotation {
	var ann ConcurrencyAnnotation
	if r == nil || r.GetNode(nodeID) == nil {
		return ann
	}
	if why := spawnedAsConcurrent(r, nodeID); why != "" {
		ann.CrossConcurrent = true
		ann.CrossConcurrentWhy = why
	}
	if field, typeName := receiverLockField(r, r.GetNode(nodeID)); field != "" {
		ann.SyncGuarded = true
		ann.SyncGuardedWhy = "receiver type " + typeName +
			" holds a lock (" + field + "); calls from here are presumptively lock-protected"
	}
	return ann
}

// spawnedAsConcurrent 判断当前节点是否被异步拉起
// 若存在至少一条 EdgeSpawns 入边，则返回可读说明文本；无则返回空字符串
// 优先从关系边元数据中获取拉起类型（协程/异步任务/ Promise/ 工作池）并生成对应描述
func spawnedAsConcurrent(r graph_store.Reader, nodeID string) string {
	for _, e := range r.GetInEdges(nodeID) {
		if e.Kind != basetypes.EdgeSpawns {
			continue
		}
		mode, _ := e.Meta[basetypes.MetaMode].(string)
		switch mode {
		case "goroutine":
			return "launched as a goroutine — runs on a different goroutine than its caller"
		case "async":
			return "launched as an async task — runs off the caller's synchronous path"
		case "promise":
			return "launched inside a promise — runs off the caller's synchronous path"
		case "worker_pool":
			return "dispatched to a worker pool — runs on a pool thread, not the caller's"
		default:
			return "launched across a concurrency boundary (spawned), not called synchronously"
		}
	}
	return ""
}

// receiverLockField 查找方法/闭包所属的接收者/父类型
// 并返回该类型下第一个锁类型字段名与类型名。
// 若当前节点不是方法、无法解析接收者类型、或类型中无锁字段，统一返回 ("", "")
func receiverLockField(r graph_store.Reader, n *basetypes.Node) (field, typeName string) {
	if n == nil || (n.Kind != basetypes.KindMethod && n.Kind != basetypes.KindClosure) {
		return "", ""
	}
	// 通过 EdgeMemberOf 归属关系找到所属主体
	// 闭包的直接归属一般是外层函数，本方法会额外跳转一层，
	// 确保定义在方法内部的闭包，仍能解析到该方法的接收者类型
	typeNode := receiverTypeOf(r, n)
	if typeNode == nil {
		return "", ""
	}
	// 遍历目标类型的所有入向归属边，筛选其下属字段
	for _, e := range r.GetInEdges(typeNode.ID) {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		fn := r.GetNode(e.From)
		if fn == nil || fn.Kind != basetypes.KindField {
			continue
		}
		ft, _ := fn.Meta[basetypes.MetaFieldType].(string)
		if isLockTypeName(ft) {
			return fn.Name, typeNode.Name
		}
	}
	return "", ""
}

// receiverTypeOf 解析方法、闭包所属的类型/接口节点
// 普通方法：通过 EdgeMemberOf 直接关联到自身接收者类型
// 闭包：先找到外层包裹的函数/方法；若外层是方法，则再向上跳转一层归属关系，
// 保证方法内部定义的闭包也能追溯到该方法的接收者类型
// 仅最多两层跳转查找，未能找到类型/接口节点则返回 nil
func receiverTypeOf(r graph_store.Reader, n *basetypes.Node) *basetypes.Node {
	for _, e := range r.GetOutEdges(n.ID) {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		owner := r.GetNode(e.To)
		if owner == nil {
			continue
		}
		if owner.Kind == basetypes.KindType || owner.Kind == basetypes.KindInterface {
			return owner
		}
		// Closure → enclosing method → receiver type (second hop).
		if n.Kind == basetypes.KindClosure && owner.Kind == basetypes.KindMethod {
			for _, e2 := range r.GetOutEdges(owner.ID) {
				if e2.Kind != basetypes.EdgeMemberOf {
					continue
				}
				t := r.GetNode(e2.To)
				if t != nil && (t.Kind == basetypes.KindType || t.Kind == basetypes.KindInterface) {
					return t
				}
			}
		}
	}
	return nil
}

// isLockTypeName 判断字段类型字符串是否为互斥锁类同步原语
// 匹配规则：只识别末尾基础类型名，自动兼容包/模块命名空间前缀、单层指针/引用符号
// 支持 Go、Rust、Java、C# 多语言，仅针对能产出带类型字段节点的语言生效
func isLockTypeName(fieldType string) bool {
	t := strings.TrimSpace(fieldType)
	if t == "" {
		return false
	}
	t = strings.TrimPrefix(t, "*") // Go pointer-to-mutex
	t = strings.TrimPrefix(t, "&") // Rust reference
	// Drop a generic parameter list — Rust's Mutex<T> / RwLock<T>,
	// C#'s lock wrappers — so the bare type name is what we test.
	if i := strings.IndexByte(t, '<'); i >= 0 {
		t = t[:i]
	}
	// Reduce a qualified path to its trailing segment.
	for _, sep := range []string{"::", "."} {
		if i := strings.LastIndex(t, sep); i >= 0 {
			t = t[i+len(sep):]
		}
	}
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "mutex", "rwmutex", // Go sync.Mutex / sync.RWMutex
		"rwlock",                 // Rust std::sync::RwLock
		"reentrantlock",          // Java ReentrantLock
		"reentrantreadwritelock", // Java ReentrantReadWriteLock
		"readwritelock", "lock",  // Java Lock / ReadWriteLock interfaces
		"semaphore",            // Java / C# Semaphore
		"semaphoreslim",        // C# SemaphoreSlim
		"readerwriterlockslim", // C# ReaderWriterLockSlim
		"spinlock":             // Rust spin::Mutex-style / C# SpinLock
		return true
	}
	return false
}
