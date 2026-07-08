package graph_memory

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// addNodeToBucket 将节点写入分组容器，保证幂等性
// 逻辑：若该ID节点已存在，则直接原地覆盖原有数据；不存在则追加至列表末尾
// 同步更新位置索引，记录节点所在下标
func addNodeToBucket(bucket map[string][]*basetypes.Node, idx map[string]map[string]int, key, id string, n *basetypes.Node) {
	// 先查询位置索引，判断节点是否已存在
	if inner, ok := idx[key]; ok {
		if pos, exists := inner[id]; exists {
			// 节点已存在，直接覆盖原有位置数据
			bucket[key][pos] = n
			return
		}
	}

	// 节点不存在，追加到列表尾部
	pos := len(bucket[key])
	bucket[key] = append(bucket[key], n)

	// 初始化/更新位置索引
	inner, ok := idx[key]
	if !ok {
		inner = make(map[string]int)
		idx[key] = inner
	}
	inner[id] = pos
}

// removeNodeFromBucket 采用「末尾交换法」从分组容器中删除指定节点
// 交换后同步更新被移至当前位置节点的索引下标；目标节点不存在则直接返回
// 当分组内所有节点均被删除时，主动清理容器与辅助索引，释放内存
func removeNodeFromBucket(bucket map[string][]*basetypes.Node, idx map[string]map[string]int, key, id string) {
	// 该分组无索引记录，直接返回
	inner, ok := idx[key]
	if !ok {
		return
	}
	// 目标节点不存在，直接返回
	pos, exists := inner[id]
	if !exists {
		return
	}

	slice := bucket[key]
	lastIdx := len(slice) - 1

	// 待删除位置不是列表末尾：将末尾元素交换到当前位置，并更新其索引
	if pos != lastIdx {
		swappedNode := slice[lastIdx]
		slice[pos] = swappedNode
		inner[swappedNode.ID] = pos
	}

	// 截断切片，移除原末尾元素（即待删除节点）
	slice = slice[:lastIdx]
	// 删除当前节点的索引记录
	delete(inner, id)

	// 当前分组已无节点：清理分组索引与数据容器
	if len(inner) == 0 {
		delete(idx, key)
		delete(bucket, key)
	} else {
		bucket[key] = slice
	}
}

// addEdgeToBucket 将边e加入bucket[key]。若该逻辑标识(edgeKey)已存在，则原地覆盖。
// 返回值：
//
//	inserted：是否为新插入（true=新增，false=覆盖）
//	originChanged：原地覆盖时，新边与旧边的Origin是否不同（即溯源信息升级）
//
// keys：并行切片，记录每个位置插入时的edgeKey哈希，用于removeEdgeFromBucket时
//
//	无需在可能已变更的Edge上重新计算keyOf，直接取用即可。
//
// originChanged的作用：暴露“重添加时溯源升级”而非“原地突变”的路径；
// 逻辑key不变、槽位复用，但边的身份已变。AddEdge会将此信号汇入图级
// 身份修订计数器，使重添加路径与显式SetEdgeProvenance调用一样可观测。
func addEdgeToBucket(
	bucket map[string][]*basetypes.Edge,
	keys map[string][]basetypes.EdgeHash,
	idx map[string]map[basetypes.EdgeHash]int,
	key string,
	e *basetypes.Edge,
) (inserted, originChanged bool) {
	// 计算当前边的逻辑哈希（edgeKey → edgeHash）
	h := basetypes.HashEdgeKey(basetypes.KeyOf(e))

	// 1. 索引已存在 → 检查是否命中
	if inner, ok := idx[key]; ok {
		if pos, exists := inner[h]; exists {
			// 命中：原地覆盖
			old := bucket[key][pos]
			// 仅当旧边非空、且与新边不是同一对象、且Origin不同时，才标记originChanged
			originChanged = old != nil && old != e && old.Origin != e.Origin
			bucket[key][pos] = e
			// keys[key][pos]无需更新：逻辑key不变，哈希不变
			return false, originChanged
		}
	}

	// 2. 未命中：尾部追加
	pos := len(bucket[key])
	bucket[key] = append(bucket[key], e) // 追加边
	keys[key] = append(keys[key], h)     // 同步记录哈希（供删除时用）

	// 确保索引存在并写入新位置
	inner, ok := idx[key]
	if !ok {
		inner = make(map[basetypes.EdgeHash]int)
		idx[key] = inner
	}
	inner[h] = pos

	return true, false
}

// removeEdgeFromBucket 采用末尾交换法删除指定哈希的关联边，同步维护配套辅助索引与哈希记录
// 目标边不存在则直接返回 false；删除成功返回 true
// 重要说明：交换元素时必须使用**插入时原始哈希值**，禁止现场重新计算
// 原因：解析流程可能修改边的目标节点，实时计算哈希会与历史索引不匹配，引发索引越界崩溃
func removeEdgeFromBucket(bucket map[string][]*basetypes.Edge, keys map[string][]basetypes.EdgeHash, idx map[string]map[basetypes.EdgeHash]int, key string, k basetypes.EdgeHash) bool {
	// 该分组无索引数据，直接返回
	inner, ok := idx[key]
	if !ok {
		return false
	}
	// 目标边哈希不存在，直接返回
	pos, exists := inner[k]
	if !exists {
		return false
	}

	slice := bucket[key]
	keySlice := keys[key]
	lastIdx := len(slice) - 1

	// 待删除位置非末尾：交换末尾元素至当前位置，并更新对应索引与哈希记录
	if pos != lastIdx {
		slice[pos] = slice[lastIdx]
		// 读取该位置原始入库哈希，而非实时重新计算
		swappedKey := keySlice[lastIdx]
		keySlice[pos] = swappedKey
		inner[swappedKey] = pos
	}

	// 截断切片，移除原末尾数据（完成删除）
	slice = slice[:lastIdx]
	keySlice = keySlice[:lastIdx]
	// 清理当前边的索引记录
	delete(inner, k)

	// 分组内数据已清空，彻底删除分组相关容器释放内存
	if len(inner) == 0 {
		delete(idx, key)
		delete(bucket, key)
		delete(keys, key)
	} else {
		bucket[key] = slice
		keys[key] = keySlice
	}

	return true
}
