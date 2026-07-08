package graph_memory

import (
	"iter"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// NodesByKinds 内存参考实现：多类型节点批量查询
// 遍历每种节点类型并调用单类型迭代器，整体开销与传统全量节点遍历过滤逻辑一致
// 该接口核心优化体现在磁盘后端：使用 IN 条件查询替代全量节点拉取，大幅提升性能
// 提前对节点类型去重，避免重复扫描同一类型节点，行为与磁盘后端保持一致
// 传入空类型列表直接返回 nil，不访问存储
func (g *Graph) NodesByKinds(kinds []basetypes.NodeKind) []*basetypes.Node {
	if len(kinds) == 0 {
		return nil
	}
	seen := make(map[basetypes.NodeKind]struct{}, len(kinds))
	var out []*basetypes.Node
	for _, k := range kinds {
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		for n := range g.NodesByKind(k) {
			if n == nil {
				continue
			}
			out = append(out, n)
		}
	}
	return out
}

// NodesInFilesByKind 内存参考实现：按文件+节点类型联合查询节点
// 在指定节点类型基础上，再过滤出属于目标文件列表的节点
// 内存端逻辑与原有本地遍历过滤逻辑一致；磁盘后端可直接在存储层完成筛选，
// 避免加载海量全量节点数据，仅返回最终有效结果
func (g *Graph) NodesInFilesByKind(files []string, kinds []basetypes.NodeKind) []*basetypes.Node {
	if len(files) == 0 || len(kinds) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(files))
	for _, f := range files {
		if f == "" {
			continue
		}
		wanted[f] = struct{}{}
	}
	if len(wanted) == 0 {
		return nil
	}
	// Dedup the kinds so a sloppy caller doesn't double-scan.
	seenKind := make(map[basetypes.NodeKind]struct{}, len(kinds))
	var out []*basetypes.Node
	for _, k := range kinds {
		if _, ok := seenKind[k]; ok {
			continue
		}
		seenKind[k] = struct{}{}
		for n := range g.NodesByKind(k) {
			if n == nil {
				continue
			}
			if _, ok := wanted[n.FilePath]; !ok {
				continue
			}
			out = append(out, n)
		}
	}
	return out
}

// DrainNodes 迭代输出所有节点，并逐分片释放图谱内部节点存储
// 迭代完成后图谱内节点数量清零；专为一次性持久化场景设计
// 对比 AllNodes：后者会全程持有完整大图内存，本方法每处理完一个分片就释放对应内存
// 大型工程可逐步回收内存，避免长时间占用 GB 级堆内存，降低 GC 压力
//
// 约束：执行期间图谱结构保持合法，仅清空节点映射表，边与其他索引不受影响
// 可与 DrainEdges 任意顺序调用；两个方法均为破坏性操作，重复调用无数据输出（幂等）
func (g *Graph) DrainNodes() iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, s := range g.shards {
			s.mu.Lock()
			nodes := s.nodes
			// Replace with an empty map so the shard's read methods
			// keep working (return zero) instead of nil-panicking.
			s.nodes = map[string]*basetypes.Node{}
			s.byFile = map[string][]*basetypes.Node{}
			s.byName = map[string][]*basetypes.Node{}
			s.byQual = map[string]*basetypes.Node{}
			s.byRepo = map[string][]*basetypes.Node{}
			s.byFileIdx = map[string]map[string]int{}
			s.byNameIdx = map[string]map[string]int{}
			s.byRepoIdx = map[string]map[string]int{}
			s.mu.Unlock()
			for _, n := range nodes {
				if !yield(n) {
					return
				}
			}
			// nodes goes out of scope here — the shard's old map plus
			// every *Node it referenced is now GC-eligible (assuming
			// the caller has dropped any remaining reference).
		}
	}
}

// GetNodesByQualNames 批量根据全限定名查询节点，是 GetNodeByQualName 的批量版本
// 仅返回存在对应节点的全限定名，结果中缺失的键代表未找到节点
// 内存实现依托分片全限定名索引，单次查询复杂度为 O(1)；
// 该接口主要为对齐存储层接口规范，磁盘后端可将多次单条查询合并为一次批量检索，提升查询效率
func (g *Graph) GetNodesByQualNames(qualNames []string) map[string]*basetypes.Node {
	out := make(map[string]*basetypes.Node, len(qualNames))
	for _, q := range qualNames {
		if q == "" {
			continue
		}
		if _, done := out[q]; done {
			continue
		}
		for _, s := range g.shards {
			s.mu.RLock()
			n, ok := s.byQual[q]
			s.mu.RUnlock()
			if ok {
				out[q] = n
				break
			}
		}
	}
	return out
}

// FindNodesByName 根据短名称查询所有匹配的节点
//
// 实现逻辑：遍历所有分片的名称索引集合
// 采用两次遍历方案：先统计总数量再统一分配内存，用每分片多一次读锁开销
// 换取一次性合理大小的内存分配；旧版单轮追加写法会在热点分片上多次触发切片扩容，
// 冷启动内存分析显示该问题累计产生 5.22GB 内存分配，占比达 14%。
// 对于 Visit、init、create 这类同名节点数量多的名称，本优化收益尤为明显。
func (g *Graph) FindNodesByName(name string) []*basetypes.Node {
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		total += len(s.byName[name])
		s.mu.RUnlock()
	}
	if total == 0 {
		return nil
	}
	out := make([]*basetypes.Node, 0, total)
	for _, s := range g.shards {
		s.mu.RLock()
		if src := s.byName[name]; len(src) > 0 {
			out = append(out, src...)
		}
		s.mu.RUnlock()
	}
	return out
}

// FindNodesByNameInRepo 在指定仓库内根据短名称查询节点
// 匹配范围包含：归属当前仓库的节点，以及仓库前缀为空的合成节点/标准库节点
// 这类空仓库节点按约定与目标仓库视为同一作用域
//
// 功能等价于先全量查同名节点再按仓库过滤，但本实现省去中间临时切片，减少内存开销
// 若仓库前缀为空（单仓库图谱场景），行为与 FindNodesByName 完全一致
func (g *Graph) FindNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return g.FindNodesByName(name)
	}
	// First pass: count matches that pass the repo filter. Counting in
	// a separate pass keeps `out` right-sized even when ~95% of the
	// byName bucket lives in unrelated repos.
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byName[name] {
			if n.RepoPrefix == "" || n.RepoPrefix == repoPrefix {
				total++
			}
		}
		s.mu.RUnlock()
	}
	if total == 0 {
		return nil
	}
	out := make([]*basetypes.Node, 0, total)
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byName[name] {
			if n.RepoPrefix == "" || n.RepoPrefix == repoPrefix {
				out = append(out, n)
			}
		}
		s.mu.RUnlock()
	}
	return out
}

// FindNodesByNameContaining 模糊查询节点：匹配名称中包含指定子串的节点（不区分大小写）
// 内存端未维护名称子串索引，因此直接遍历按精确名称分组的索引集合；
// 该遍历开销与逐个执行精确名称查询的成本基本持平
// limit 限制返回结果条数，传 0 表示不限制数量
//
// 结果顺序说明：单个分片内遍历顺序固定，但跨分片整体顺序不保证稳定，
// 如需固定有序，需由调用方自行排序处理
func (g *Graph) FindNodesByNameContaining(substr string, limit int) []*basetypes.Node {
	if substr == "" {
		return nil
	}
	needle := strings.ToLower(substr)
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		for name, bucket := range s.byName {
			if !strings.Contains(strings.ToLower(name), needle) {
				continue
			}
			out = append(out, bucket...)
			if limit > 0 && len(out) >= limit {
				s.mu.RUnlock()
				return out[:limit]
			}
		}
		s.mu.RUnlock()
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
