package graph_memory

// lockTwoWrite 按分片下标升序对两个分片加写锁，避免死锁
// 若两个ID归属同一个分片，仅加一次锁；返回解锁闭包，供调用方通过 defer 执行解锁
func (g *Graph) lockTwoWrite(idA, idB string) func() {
	a := shardIdx(idA)
	b := shardIdx(idB)
	if a == b {
		s := g.shards[a]
		s.mu.Lock()
		return s.mu.Unlock
	}
	lo, hi := a, b
	if lo > hi {
		lo, hi = hi, lo
	}
	sLo := g.shards[lo]
	sHi := g.shards[hi]
	sLo.mu.Lock()
	sHi.mu.Lock()
	return func() {
		sHi.mu.Unlock()
		sLo.mu.Unlock()
	}
}

// lockThreeWrite 对最多三个分片加写锁：按下标升序加锁，并自动合并重复分片
// 供边重定向逻辑 ReindexEdge 使用；该操作会修改源分片的出边索引、以及两处入边容器
// 若漏锁任意分片，会与并发 AddEdge 产生竞态，触发 addEdgeToBucket 中 map 并发读写 panic
func (g *Graph) lockThreeWrite(idA, idB, idC string) func() {
	a, b, c := shardIdx(idA), shardIdx(idB), shardIdx(idC)
	// Sort (a, b, c) ascending without allocating a slice.
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	// Dedupe: lock each distinct index once.
	idxs := [3]int{a, -1, -1}
	n := 1
	if b != a {
		idxs[n] = b
		n++
	}
	if c != b && c != a {
		idxs[n] = c
		n++
	}
	for i := 0; i < n; i++ {
		g.shards[idxs[i]].mu.Lock()
	}
	return func() {
		for i := n - 1; i >= 0; i-- {
			g.shards[idxs[i]].mu.Unlock()
		}
	}
}

// lockAllWrite / lockAllRead 按顺序为所有分片加锁
// 适用于需要操作全图数据的场景：全节点遍历、全局统计、仓库数据驱逐等
// 调用后必须配对执行 unlockAllWrite / unlockAllRead 完成解锁
func (g *Graph) lockAllWrite() {
	for _, s := range g.shards {
		s.mu.Lock()
	}
}

// unlockAllWrite 逆序释放所有分片的写锁
// 与 lockAllWrite 成对使用，遵循「正序加锁、逆序解锁」规范
func (g *Graph) unlockAllWrite() {
	for i := len(g.shards) - 1; i >= 0; i-- {
		g.shards[i].mu.Unlock()
	}
}

// lockAllRead 按顺序为所有分片添加读共享锁
// 用于全图只读操作，读锁之间可并发，会阻塞所有写操作
func (g *Graph) lockAllRead() {
	for _, s := range g.shards {
		s.mu.RLock()
	}
}

// unlockAllRead 逆序释放所有分片的读共享锁
// 必须与 lockAllRead 成对调用，防止锁泄漏
func (g *Graph) unlockAllRead() {
	for i := len(g.shards) - 1; i >= 0; i-- {
		g.shards[i].mu.RUnlock()
	}
}
