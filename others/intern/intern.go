// Package intern 提供进程全局字符串驻留（串池）表
//
// 代码知识图的存储特点：
// 1. 每个节点自身存储一份节点ID；
// 2. 每条关联边的两端都会重复存储引用的节点ID；
// 3. 每个文件内定义的所有节点都会重复存储同一份文件路径。
// 多仓库批量预热加载阶段，大量字符串会通过 `repoPrefix + "/" + id` 实时拼接生成全新字符串；
// 内存采样分析显示，仅这类拼接字符串就会占用约425MB常驻内存。
// 字符串驻留机制会把所有内容完全相同的重复字符串统一映射到同一份底层字符数组，消除内存重复占用。
//
// 驻留表为进程全局单例，**不会主动缩容回收**：即便所有引用该字符串的仓库后续被驱逐清理，驻留后的字符串也会一直存活到进程退出。
// 这是刻意的取舍设计：节点ID、文件路径这类字符串基数有限、重复度极高，固定大小的驻留表带来的内存开销，远低于重复字符串造成的内存浪费。
package intern

import "sync"

// shardCount 将字符串查询分散到多组独立分片锁，避免多仓库预热协程争抢同一把全局互斥锁造成串行阻塞
// 分片数64：既能缩小每个分片map的容量，又不会产生过多分片带来额外内存损耗
const shardCount = 64

// shard 单个分片结构，独立读写锁+独立字符串映射表
type shard struct {
	mu sync.RWMutex
	m  map[string]string
}

var shards [shardCount]*shard

func init() {
	for i := range shards {
		shards[i] = &shard{m: make(map[string]string)}
	}
}

// shardFor 通过 FNV-1a 哈希算法计算字符串归属分片
// 手动内联哈希逻辑，不引入标准库 hash/fnv，避免每次调用都创建哈希对象产生内存分配
func shardFor(s string) *shard {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return shards[h%shardCount]
}

// String 返回输入字符串的全局唯一驻留实例
// 所有内容相等的字符串调用该方法都会返回同一份底层数组，调用方可以丢弃自身原字符串副本释放内存
// 空字符串特殊处理，直接返回不操作驻留表；并发安全，支持多协程同时调用
func String(s string) string {
	if s == "" {
		return ""
	}
	sh := shardFor(s)
	sh.mu.RLock()
	c, ok := sh.m[s]
	sh.mu.RUnlock()
	if ok {
		return c
	}
	sh.mu.Lock()
	if c, ok = sh.m[s]; !ok {
		sh.m[s] = s
		c = s
	}
	sh.mu.Unlock()
	return c
}

// Len 统计当前驻留表中不重复字符串总数量，仅用于诊断监控、单元测试
func Len() int {
	n := 0
	for _, sh := range shards {
		sh.mu.RLock()
		n += len(sh.m)
		sh.mu.RUnlock()
	}
	return n
}
