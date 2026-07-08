// Package graph_sqlite 基于SQLite实现持久化版本 graph.Store 图存储接口
// 采用纯Go实现 modernc.org/sqlite 驱动，该链路完全无CGO依赖；同时与内存版存储共用一套一致性测试用例（见 internal/graph/storetest）。
//
// 热点查询语句在 Open 打开库时预编译为预处理语句，Close 时统一关闭释放。
// 所有写操作通过单条Go层互斥锁串行保护：SQLite内部本身会串行写入，上层再加锁可以避免并发8个写入器一致性测试时大量 SQLITE_BUSY 锁竞争报错；
// 读操作在WAL预写日志模式下仍可并发执行，不受写入锁阻塞。
//
// 节点Meta字典统一序列化为JSON存入库（实现代码见 meta_json.go）；空/nil的元数据直接存NULL，空元数据场景不会额外占用行存储开销。
//
// EdgeIdentityRevisions 采用内存原子计数器维护：对齐内存存储的单调变更标记，用于感知图溯源信息发生变更；
// 该计数器不需要进程重启持久化，内存版每次New都会重置，因此约定为进程生命周期内有效。
package graph_sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"

	_ "modernc.org/sqlite"
)

// Store SQLite持久化图存储实现，完整实现 graph_store.Store 接口
type Store struct {
	db *sql.DB // sqlite数据库原生句柄

	// dbPath 磁盘sqlite文件路径，用于磁盘占用指标采集上报；
	// WAL预写日志水位指标会暴露在服务健康接口，便于观测日志无限膨胀占满磁盘问题
	dbPath string

	// writeMu 写入互斥锁，所有修改操作串行化
	// SQLite内部写入本身串行，Go层再加锁将大量SQLITE_BUSY锁等待转化为统一的互斥锁等待，保证并发一致性测试结果稳定可预期
	writeMu sync.Mutex

	// resolveMu 图解析专用协调锁，由跨仓库/时序/外部解析流程持有，防止多条边修改逻辑交替执行产生错乱
	// 和writeMu分离：解析流程可以跨多次写入批量持有该锁，不会阻塞业务稳态无关写入操作
	resolveMu sync.Mutex

	edgeIdentityRevs atomic.Int64 // 边溯源变更单调计数器，内存原子变量

	// WAL预写日志后台循环生命周期控制
	// WAL模式下COMMIT仅追加写入wal文件；页面迁移入主库、wal文件复用需要执行检查点操作。
	// SQLite默认被动自动检查点只会原地复用wal文件、不会缩小文件体积；
	// 持续写入且存在长期读连接（连接池+外部进程持有库）时wal文件会持续膨胀维持高位占用。
	// runCheckpointLoop 定时执行 `PRAGMA wal_checkpoint(TRUNCATE)` 将日志刷入主库并截断缩小文件；内存库无WAL，该字段为nil。
	stopCheckpoint chan struct{} // Close发送关闭信号终止循环
	checkpointDone chan struct{} // 循环退出后关闭，用于同步等待循环结束
	stopOnce       sync.Once     // 保证停止wal循环操作幂等，多次Close不会重复执行

	// bundles 基于内容哈希、按包维度缓存的符号查询缓存 SearchSymbolBundles
	// 查询命中缓存包（内容指纹未变更）直接返回缓存节点+出入边，无需全量遍历节点与关联边；
	// 首次调用 SetBundleFingerprints 才初始化缓存指针（由分析流程注入）；缓存nil时查询走原始无缓存逻辑
	bundles *bundleCache

	// 预编译SQL预处理语句，Open阶段一次性编译，Close统一关闭释放
	stmtInsertNode         *sql.Stmt
	stmtGetNode            *sql.Stmt
	stmtGetNodeByQual      *sql.Stmt
	stmtFindByName         *sql.Stmt
	stmtFindByNameInRepo   *sql.Stmt
	stmtFileNodes          *sql.Stmt
	stmtRepoNodes          *sql.Stmt
	stmtAllNodes           *sql.Stmt
	stmtNodeCount          *sql.Stmt
	stmtRepoPrefixes       *sql.Stmt
	stmtRepoStatsNodes     *sql.Stmt
	stmtRepoStatsEdges     *sql.Stmt
	stmtRepoNodeCount      *sql.Stmt
	stmtRepoEdgeCount      *sql.Stmt
	stmtAllRepoCountsNodes *sql.Stmt
	stmtAllRepoCountsEdges *sql.Stmt
	stmtStatsByKind        *sql.Stmt
	stmtStatsByLanguage    *sql.Stmt

	stmtInsertEdge       *sql.Stmt
	stmtOutEdges         *sql.Stmt
	stmtInEdges          *sql.Stmt
	stmtRepoEdges        *sql.Stmt
	stmtAllEdges         *sql.Stmt
	stmtEdgeCount        *sql.Stmt
	stmtRemoveEdge       *sql.Stmt
	stmtUpdateEdgeOrigin *sql.Stmt
	stmtUpdateEdgeAttrs  *sql.Stmt
	stmtSelectEdgeOrigin *sql.Stmt
	stmtDeleteEdgeByKey  *sql.Stmt

	stmtSelectFileNodeIDs *sql.Stmt
	stmtSelectRepoNodeIDs *sql.Stmt
	stmtDeleteNodeByFile  *sql.Stmt
	stmtDeleteNodeByRepo  *sql.Stmt
}

// 编译期静态断言：*Store 完全实现 graph_store.Store 接口
var _ graph_store.Store = (*Store)(nil)

// ResolveMutex 返回图解析流程专用协调互斥锁，用于串行化跨仓库/时序/外部解析的边修改操作
// 与writeMu写入锁分离：解析流程可跨多次写入持有，不会阻塞稳态无关写入
func (s *Store) ResolveMutex() *sync.Mutex { return &s.resolveMu }

// Open 创建/打开指定路径SQLite数据库，执行表结构迁移，预编译所有热点预处理语句
// 默认开启WAL预写日志、同步模式NORMAL，平衡写入吞吐量与持久化可靠性，是嵌入式SQLite高写入负载标准配置
// 传入 ":memory:" 打开进程内临时内存库，适合单元测试无需落盘持久化场景
func Open(path string) (*Store, error) {
	// Pragmas: WAL + synchronous=NORMAL is the standard write-heavy
	// embedded tradeoff. cache_size(-32768) gives each pooled connection a
	// 32 MiB page cache; temp_store(MEMORY) keeps GROUP BY / ORDER BY scratch
	// off disk; mmap_size(256 MiB) lets reads fault pages straight from the
	// OS page cache instead of copying through SQLite's. These materially
	// speed the resolver/query phases on a large graph.
	//
	// journal_size_limit(64 MiB) caps the -wal high-water mark: after any
	// checkpoint SQLite truncates the WAL back down to this size instead of
	// leaving it at whatever it grew to. Without it the WAL only ratchets
	// up (a passive checkpoint reuses the file in place, never shrinking
	// it), which is how a 535 MB DB ends up with an 11 GB -wal. This bounds
	// the file even between the explicit TRUNCATE checkpoints runCheckpointLoop
	// issues, and even if that loop is not running.
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(OFF)&_pragma=cache_size(-32768)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)&_pragma=journal_size_limit(67108864)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	// Pool up to NumCPU connections so the resolver's parallel
	// worker fan-out (NumCPU goroutines doing FindNodesByName /
	// GetNode / GetOutEdges concurrently) doesn't serialise through
	// a single connection — the dominant gap between the SQLite and
	// bbolt backends on the bench's resolver stage was exactly that.
	// SQLite's WAL mode allows concurrent readers across multiple
	// connections; writes still serialise via writeMu on the Go
	// side, then via SQLite's internal write lock. Every connection
	// the pool opens picks up the journal-mode / synchronous /
	// busy-timeout pragmas from the DSN above, so we don't need to
	// pin one connection to "remember" them.
	db.SetMaxOpenConns(runtime.NumCPU())

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite schema: %w", err)
	}
	// edges_external is a partial index over exactly the external-call
	// terminals, so ExternalCallCandidateEdges scans a tiny index instead
	// of the full edges table. Built from the shared predicate const (not
	// inlined in schemaSQL) so the index WHERE and the query WHERE stay
	// byte-identical — SQLite only uses a partial index when the query's
	// WHERE matches the index's.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS edges_external ON edges(kind) WHERE ` + externalCallTargetPredicate); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite edges_external index: %w", err)
	}
	// Add the promoted node columns to databases created before they
	// existed (CREATE TABLE IF NOT EXISTS won't alter an existing table).
	// Must run before prepare(), whose node INSERT references them.
	if err := ensureNodeColumns(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite node columns: %w", err)
	}

	s := &Store{db: db, dbPath: path}
	// Initialise the bundle cache at construction so its pointer is
	// never written after Open — concurrent SearchSymbolBundles reads
	// and SetBundleFingerprints writes then race only on the cache's
	// own mutex-guarded maps, not on the Store field. The cache stays
	// inert (every lookup a miss) until the daemon supplies fingerprints.
	s.bundles = &bundleCache{
		fingerprints: map[string]uint64{},
		entries:      map[string]*bundleCacheEntry{},
	}
	if err := s.prepare(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite prepare: %w", err)
	}
	// In-memory databases have no WAL file to drain, so the periodic
	// checkpoint is pointless there (and would leak a goroutine per
	// short-lived test store). Only run it for on-disk stores.
	if !strings.Contains(path, ":memory:") {
		s.stopCheckpoint = make(chan struct{})
		s.checkpointDone = make(chan struct{})
		go s.runCheckpointLoop(walCheckpointInterval)
	}
	return s, nil
}

// walCheckpointInterval runCheckpointLoop定时刷写截断WAL日志的周期，5分钟
// 稳态写入场景下控制日志体积上限，不会频繁触发检查点造成性能损耗；
// DSN配置journal_size_limit控制两次检查点之间日志最大膨胀尺寸
const walCheckpointInterval = 5 * time.Minute

// runCheckpointLoop 后台循环定时执行WAL截断检查点，收到停止信号退出
// 尽力执行：存在读写占用日志无法完整刷入时仅截断可落盘部分，下一轮周期重试
func (s *Store) runCheckpointLoop(interval time.Duration) {
	defer close(s.checkpointDone)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCheckpoint:
			return
		case <-ticker.C:
			_ = s.CheckpointWAL()
		}
	}
}

// CheckpointWAL 手动执行PRAGMA wal_checkpoint(TRUNCATE)，将预写日志全部刷入主库并截断wal文件至0大小
// SQLite默认被动检查点仅复用日志空间不回收磁盘；TRUNCATE模式会释放磁盘空间。
// 对外暴露接口，支持服务关闭流程、运维命令手动强制刷盘；后台定时器周期调用。执行不加写入锁，SQLite内部协调检查点与写入操作
func (s *Store) CheckpointWAL() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// stopCheckpointLoop 发送停止信号并阻塞等待WAL后台循环完全退出，保证Close前无正在执行的检查点事务
// 幂等方法，多次调用无副作用
func (s *Store) stopCheckpointLoop() {
	s.stopOnce.Do(func() {
		if s.stopCheckpoint != nil {
			close(s.stopCheckpoint)
			<-s.checkpointDone
		}
	})
}

// Close 关闭所有预处理语句与底层sql.DB数据库句柄
// 先停止WAL后台循环，执行一次最终截断检查点，优雅退出时回收wal磁盘空间，不会残留膨胀日志文件
func (s *Store) Close() error {
	s.stopCheckpointLoop()
	if s.checkpointDone != nil { // on-disk store: drain the WAL one last time
		_ = s.CheckpointWAL()
	}
	stmts := []*sql.Stmt{
		s.stmtInsertNode, s.stmtGetNode, s.stmtGetNodeByQual,
		s.stmtFindByName, s.stmtFindByNameInRepo,
		s.stmtFileNodes, s.stmtRepoNodes,
		s.stmtAllNodes, s.stmtNodeCount, s.stmtRepoPrefixes,
		s.stmtRepoStatsNodes, s.stmtRepoStatsEdges,
		s.stmtRepoNodeCount, s.stmtRepoEdgeCount,
		s.stmtAllRepoCountsNodes, s.stmtAllRepoCountsEdges,
		s.stmtStatsByKind, s.stmtStatsByLanguage,
		s.stmtInsertEdge, s.stmtOutEdges, s.stmtInEdges,
		s.stmtRepoEdges,
		s.stmtAllEdges, s.stmtEdgeCount, s.stmtRemoveEdge,
		s.stmtUpdateEdgeOrigin, s.stmtUpdateEdgeAttrs, s.stmtSelectEdgeOrigin, s.stmtDeleteEdgeByKey,
		s.stmtSelectFileNodeIDs, s.stmtSelectRepoNodeIDs,
		s.stmtDeleteNodeByFile, s.stmtDeleteNodeByRepo,
	}
	for _, st := range stmts {
		if st != nil {
			_ = st.Close()
		}
	}
	return s.db.Close()
}

// prepare 预编译全部节点、边、统计、删除相关SQL预处理语句，存储至Store对应字段
func (s *Store) prepare() error {
	var err error
	prep := func(out **sql.Stmt, q string) {
		if err != nil {
			return
		}
		var st *sql.Stmt
		st, err = s.db.Prepare(q)
		if err != nil {
			err = fmt.Errorf("prepare %q: %w", q, err)
			return
		}
		*out = st
	}

	const nodeCols = lookupNodeCols

	prep(&s.stmtInsertNode,
		`INSERT OR REPLACE INTO nodes (`+nodeCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	prep(&s.stmtGetNode,
		`SELECT `+nodeCols+` FROM nodes WHERE id = ?`)
	prep(&s.stmtGetNodeByQual,
		`SELECT `+nodeCols+` FROM nodes WHERE qual_name = ? LIMIT 1`)
	prep(&s.stmtFindByName,
		`SELECT `+nodeCols+` FROM nodes WHERE name = ?`)
	prep(&s.stmtFindByNameInRepo,
		`SELECT `+nodeCols+` FROM nodes WHERE name = ? AND repo_prefix = ?`)
	prep(&s.stmtFileNodes,
		`SELECT `+nodeCols+` FROM nodes WHERE file_path = ?`)
	prep(&s.stmtRepoNodes,
		`SELECT `+nodeCols+` FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtAllNodes,
		`SELECT `+nodeCols+` FROM nodes`)
	prep(&s.stmtNodeCount,
		`SELECT COUNT(*) FROM nodes`)
	prep(&s.stmtRepoPrefixes,
		`SELECT DISTINCT repo_prefix FROM nodes WHERE repo_prefix <> ''`)

	prep(&s.stmtRepoStatsNodes,
		`SELECT repo_prefix, kind, language, COUNT(*) FROM nodes WHERE repo_prefix <> '' GROUP BY repo_prefix, kind, language`)
	prep(&s.stmtRepoStatsEdges,
		`SELECT n.repo_prefix, COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix <> ''
		 GROUP BY n.repo_prefix`)
	prep(&s.stmtRepoNodeCount,
		`SELECT COUNT(*) FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtRepoEdgeCount,
		`SELECT COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix = ?`)
	prep(&s.stmtAllRepoCountsNodes,
		`SELECT repo_prefix, COUNT(*) FROM nodes WHERE repo_prefix <> '' GROUP BY repo_prefix`)
	prep(&s.stmtAllRepoCountsEdges,
		`SELECT n.repo_prefix, COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix <> ''
		 GROUP BY n.repo_prefix`)

	prep(&s.stmtStatsByKind,
		`SELECT kind, COUNT(*) FROM nodes GROUP BY kind`)
	prep(&s.stmtStatsByLanguage,
		`SELECT language, COUNT(*) FROM nodes GROUP BY language`)

	const edgeCols = `from_id, to_id, kind, file_path, line, confidence, confidence_label, origin, tier, cross_repo, meta`

	prep(&s.stmtInsertEdge,
		`INSERT OR IGNORE INTO edges (`+edgeCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?)`)
	prep(&s.stmtOutEdges,
		`SELECT `+edgeCols+` FROM edges WHERE from_id = ?`)
	prep(&s.stmtInEdges,
		`SELECT `+edgeCols+` FROM edges WHERE to_id = ?`)
	prep(&s.stmtRepoEdges,
		`SELECT e.from_id, e.to_id, e.kind, e.file_path, e.line,
		        e.confidence, e.confidence_label, e.origin, e.tier,
		        e.cross_repo, e.meta
		   FROM edges e
		   JOIN nodes n ON n.id = e.from_id
		  WHERE n.repo_prefix = ?`)
	prep(&s.stmtAllEdges,
		`SELECT `+edgeCols+` FROM edges`)
	prep(&s.stmtEdgeCount,
		`SELECT COUNT(*) FROM edges`)
	prep(&s.stmtRemoveEdge,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ?`)

	prep(&s.stmtSelectEdgeOrigin,
		`SELECT origin FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtUpdateEdgeOrigin,
		`UPDATE edges SET origin = ?, tier = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtUpdateEdgeAttrs,
		`UPDATE edges SET confidence = ?, confidence_label = ?, origin = ?, tier = ?, meta = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtDeleteEdgeByKey,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)

	prep(&s.stmtSelectFileNodeIDs,
		`SELECT id FROM nodes WHERE file_path = ?`)
	prep(&s.stmtSelectRepoNodeIDs,
		`SELECT id FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtDeleteNodeByFile,
		`DELETE FROM nodes WHERE file_path = ?`)
	prep(&s.stmtDeleteNodeByRepo,
		`DELETE FROM nodes WHERE repo_prefix = ?`)

	return err
}

// encodeMeta / decodeMeta live in meta_json.go (JSON codec + the
// metaWire typed DTO + the legacy-gob dual-read fallback).

// -- row scanners ---------------------------------------------------------

// scanNode 从单行查询结果扫描并反序列化为 basetypes.Node 结构体，同时解码JSON元数据、恢复升级字段
func scanNode(scanner interface {
	Scan(...any) error
}) (*basetypes.Node, error) {
	var (
		n             basetypes.Node
		metaBlob      []byte
		sig, vis, doc sql.NullString
		ext           sql.NullBool
	)
	err := scanner.Scan(
		&n.ID, &n.Kind, &n.Name, &n.QualName, &n.FilePath,
		&n.StartLine, &n.EndLine, &n.Language,
		&n.RepoPrefix, &n.WorkspaceID, &n.ProjectID,
		&sig, &vis, &doc, &ext, &metaBlob,
	)
	if err != nil {
		return nil, err
	}
	if len(metaBlob) > 0 {
		m, derr := decodeMeta(metaBlob)
		if derr != nil {
			return nil, derr
		}
		n.Meta = m
	}
	// Restore the promoted columns into Meta. They are authoritative for
	// rows written after the promotion; a NULL column (legacy gob rows)
	// is left alone so the blob-carried value survives.
	restorePromotedMeta(&n, sig, vis, doc, ext)
	return &n, nil
}

// scanEdge 单行结果扫描反序列化为 basetypes.Edge，解码边JSON元数据、转换cross_repo整型标记为布尔值
func scanEdge(scanner interface {
	Scan(...any) error
}) (*basetypes.Edge, error) {
	var (
		e         basetypes.Edge
		metaBlob  []byte
		crossRepo int64
	)
	err := scanner.Scan(
		&e.From, &e.To, &e.Kind, &e.SourceFile, &e.Line,
		&e.Confidence, &e.ConfidenceLabel, &e.Origin, &e.Tier,
		&crossRepo, &metaBlob,
	)
	if err != nil {
		return nil, err
	}
	e.CrossRepo = crossRepo != 0
	if len(metaBlob) > 0 {
		m, derr := decodeMeta(metaBlob)
		if derr != nil {
			return nil, derr
		}
		e.Meta = m
	}
	return &e, nil
}

// -- writes ---------------------------------------------------------------

// AddNode 新增/覆盖写入单个节点，基于ID幂等，重复写入同ID覆盖，行为对齐内存存储
// 跨服务代理节点为临时远程状态，直接跳过持久化；加全局写入锁执行单条插入语句
func (s *Store) AddNode(n *basetypes.Node) {
	if n == nil || n.ID == "" {
		return
	}
	// Cross-daemon proxy nodes are volatile remote-derived state and
	// must never reach disk. The durable writer is the single gate —
	// neither the resolver mint path nor the hydrator carries its own
	// "don't persist" branch. A dropped proxy node is re-minted on
	// demand after a restart.
	if n.IsProxyNode() {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.insertNodeLocked(s.stmtInsertNode, n); err != nil {
		// graph.Store.AddNode has no error channel; the in-memory
		// store can't fail either. We swallow the error here for API
		// parity; surface as a panic only on a clearly catastrophic
		// failure (closed DB), not on a transient busy.
		panicOnFatal(err)
	}
}

// insertNodeLocked 写入节点底层逻辑，编码元数据、提取升级独立字段执行INSERT REPLACE语句；已持有写入锁
func (s *Store) insertNodeLocked(stmt *sql.Stmt, n *basetypes.Node) error {
	sig, vis, doc, ext, blobMeta := extractPromotedMeta(n.Meta)
	metaBlob, err := encodeMeta(blobMeta)
	if err != nil {
		return err
	}
	_, err = stmt.Exec(
		n.ID, string(n.Kind), n.Name, n.QualName, n.FilePath,
		n.StartLine, n.EndLine, n.Language,
		n.RepoPrefix, n.WorkspaceID, n.ProjectID,
		sig, vis, doc, ext, metaBlob,
	)
	return err
}

// AddEdge 新增单条关联边，逻辑主键(from,to,kind,file_path,line)幂等，重复调用无重复写入
// 关联代理节点的临时边跳过持久化；加写入锁执行INSERT OR IGNORE
func (s *Store) AddEdge(e *basetypes.Edge) {
	if e == nil {
		return
	}
	// An edge to/from a cross-daemon proxy node is volatile and never
	// persisted (the proxy node itself is dropped at AddNode).
	if basetypes.IsProxyID(e.From) || basetypes.IsProxyID(e.To) {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.insertEdgeLocked(s.stmtInsertEdge, e); err != nil {
		panicOnFatal(err)
	}
}

// insertEdgeLocked 边插入底层逻辑，序列化边元数据、转换跨仓库布尔标记为整型，执行插入；已持有写入锁
func (s *Store) insertEdgeLocked(stmt *sql.Stmt, e *basetypes.Edge) error {
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		return err
	}
	var crossRepo int64
	if e.CrossRepo {
		crossRepo = 1
	}
	_, err = stmt.Exec(
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line,
		e.Confidence, e.ConfidenceLabel, e.Origin, e.Tier,
		crossRepo, metaBlob,
	)
	return err
}

// AddBatch 事务批量写入节点与边，相比单条提交提升10~100倍索引写入性能
// 开启单事务批量执行，过滤代理节点/代理临时边，全部写入完成统一提交
func (s *Store) AddBatch(nodes []*basetypes.Node, edges []*basetypes.Edge) {
	if len(nodes) == 0 && len(edges) == 0 {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		panicOnFatal(err)
		return
	}
	commit := false
	defer func() {
		if !commit {
			_ = tx.Rollback()
		}
	}()

	insertNode := tx.Stmt(s.stmtInsertNode)
	defer func() { _ = insertNode.Close() }()
	insertEdge := tx.Stmt(s.stmtInsertEdge)
	defer func() { _ = insertEdge.Close() }()

	for _, n := range nodes {
		if n == nil || n.ID == "" {
			continue
		}
		// Cross-daemon proxy nodes never reach disk.
		if basetypes.IsProxyNode(n) {
			continue
		}
		if err := s.insertNodeLocked(insertNode, n); err != nil {
			panicOnFatal(err)
			return
		}
	}
	for _, e := range edges {
		if e == nil {
			continue
		}
		// An edge to or from a proxy node is volatile remote-derived
		// state too; never persist it (it would dangle on reload since
		// the proxy node itself is dropped).
		if basetypes.IsProxyID(e.From) || basetypes.IsProxyID(e.To) {
			continue
		}
		if err := s.insertEdgeLocked(insertEdge, e); err != nil {
			panicOnFatal(err)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		panicOnFatal(err)
		return
	}
	commit = true
}

// SetEdgeProvenance 修改边溯源origin字段，origin实际发生变更时同步递增变更计数器
// 先查询库内原始origin避免基于内存副本误更新；加写入锁执行UPDATE，返回是否发生修改
func (s *Store) SetEdgeProvenance(e *basetypes.Edge, newOrigin string) bool {
	if e == nil {
		return false
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	// Look up the stored origin -- the caller-supplied *Edge may be a
	// detached copy whose Origin already matches newOrigin even though
	// the row still has the old value.
	var storedOrigin string
	row := s.stmtSelectEdgeOrigin.QueryRow(e.From, e.To, string(e.Kind), e.SourceFile, e.Line)
	if err := row.Scan(&storedOrigin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false
		}
		panicOnFatal(err)
		return false
	}
	if storedOrigin == newOrigin {
		return false
	}
	newTier := e.Tier
	if newTier != "" {
		newTier = basetypes.ResolvedBy(newOrigin)
	}
	if _, err := s.stmtUpdateEdgeOrigin.Exec(newOrigin, newTier, e.From, e.To, string(e.Kind), e.SourceFile, e.Line); err != nil {
		panicOnFatal(err)
		return false
	}
	// Reflect the change on the caller's struct, mirroring the
	// in-memory store which mutates the in-graph *Edge in place.
	e.Origin = newOrigin
	if e.Tier != "" {
		e.Tier = newTier
	}
	s.edgeIdentityRevs.Add(1)
	return true
}

// PersistEdgeAttributes 持久化边全部可变属性：置信度、标签、溯源、层级、元数据
// 匹配边完整逻辑主键更新整行属性，无匹配行静默忽略；用于完整溯源信息落地持久化
func (s *Store) PersistEdgeAttributes(e *basetypes.Edge) {
	if e == nil {
		return
	}
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		panicOnFatal(err)
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.stmtUpdateEdgeAttrs.Exec(
		e.Confidence, e.ConfidenceLabel, e.Origin, e.Tier, metaBlob,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line,
	); err != nil {
		panicOnFatal(err)
	}
}

// ReindexEdge 单边目标节点ID变更重建：删除旧主键记录、插入新主键边，保证唯一约束语义与内存存储完全对齐
func (s *Store) ReindexEdge(e *basetypes.Edge, oldTo string) {
	if e == nil || oldTo == e.To {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if _, err := s.stmtDeleteEdgeByKey.Exec(e.From, oldTo, string(e.Kind), e.SourceFile, e.Line); err != nil {
		panicOnFatal(err)
		return
	}
	if err := s.insertEdgeLocked(s.stmtInsertEdge, e); err != nil {
		panicOnFatal(err)
		return
	}
}

// reindexChunkSize bounds the number of edge re-binds per BEGIN/COMMIT.
// Same shape as the bbolt sibling: large enough to amortise the
// per-tx overhead (BEGIN+COMMIT plus WAL fsync) but small enough that
// the WAL doesn't balloon and a crash mid-batch only loses ≤chunk
// mutations.
const reindexChunkSize = 5000

// ReindexEdges 批量重建多条边，按reindexChunkSize分块事务执行，大幅降低大批量边修改的事务开销
func (s *Store) ReindexEdges(batch []graph_store.EdgeReindex) {
	if len(batch) == 0 {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for i := 0; i < len(batch); i += reindexChunkSize {
		end := minInt(i+reindexChunkSize, len(batch))
		chunk := batch[i:end]
		tx, err := s.db.Begin()
		if err != nil {
			panicOnFatal(err)
			return
		}
		delStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
		insStmt := tx.Stmt(s.stmtInsertEdge)
		for _, r := range chunk {
			if r.Edge == nil || r.OldTo == r.Edge.To {
				continue
			}
			if _, err := delStmt.Exec(r.Edge.From, r.OldTo, string(r.Edge.Kind), r.Edge.SourceFile, r.Edge.Line); err != nil {
				_ = tx.Rollback()
				panicOnFatal(err)
				return
			}
			if err := s.insertEdgeLocked(insStmt, r.Edge); err != nil {
				_ = tx.Rollback()
				panicOnFatal(err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			panicOnFatal(err)
			return
		}
	}
}

// SetEdgeProvenanceBatch 批量更新多条边溯源信息，分块事务执行，统计实际发生变更的边总数并递增全局变更计数器
func (s *Store) SetEdgeProvenanceBatch(batch []graph_store.EdgeProvenanceUpdate) int {
	if len(batch) == 0 {
		return 0
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	totalChanged := 0
	for i := 0; i < len(batch); i += reindexChunkSize {
		end := minInt(i+reindexChunkSize, len(batch))
		chunk := batch[i:end]
		tx, err := s.db.Begin()
		if err != nil {
			panicOnFatal(err)
			return totalChanged
		}
		selStmt := tx.Stmt(s.stmtSelectEdgeOrigin)
		updStmt := tx.Stmt(s.stmtUpdateEdgeOrigin)
		chunkChanged := 0
		for _, u := range chunk {
			if u.Edge == nil {
				continue
			}
			var storedOrigin string
			row := selStmt.QueryRow(u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line)
			if err := row.Scan(&storedOrigin); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				_ = tx.Rollback()
				panicOnFatal(err)
				return totalChanged
			}
			if storedOrigin == u.NewOrigin {
				continue
			}
			newTier := u.Edge.Tier
			if newTier != "" {
				newTier = basetypes.ResolvedBy(u.NewOrigin)
			}
			if _, err := updStmt.Exec(u.NewOrigin, newTier, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line); err != nil {
				_ = tx.Rollback()
				panicOnFatal(err)
				return totalChanged
			}
			u.Edge.Origin = u.NewOrigin
			if u.Edge.Tier != "" {
				u.Edge.Tier = newTier
			}
			chunkChanged++
		}
		if err := tx.Commit(); err != nil {
			panicOnFatal(err)
			return totalChanged
		}
		if chunkChanged > 0 {
			s.edgeIdentityRevs.Add(int64(chunkChanged))
		}
		totalChanged += chunkChanged
	}
	return totalChanged
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RemoveEdge 删除指定起点、终点、边类型的全部关联边，返回是否存在删除行
func (s *Store) RemoveEdge(from, to string, kind basetypes.EdgeKind) bool {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.stmtRemoveEdge.Exec(from, to, string(kind))
	if err != nil {
		panicOnFatal(err)
		return false
	}
	n, err := res.RowsAffected()
	if err != nil {
		panicOnFatal(err)
		return false
	}
	return n > 0
}

// EvictFile 驱逐单个文件全部数据：删除该文件所有节点、所有关联该文件节点的边，返回删除节点数、边数
func (s *Store) EvictFile(filePath string) (nodesRemoved, edgesRemoved int) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.evictByScopeLocked(s.stmtSelectFileNodeIDs, s.stmtDeleteNodeByFile, filePath)
}

// EvictRepo 驱逐指定仓库全量数据：删除仓库下所有节点与关联边，返回删除计数
func (s *Store) EvictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.evictByScopeLocked(s.stmtSelectRepoNodeIDs, s.stmtDeleteNodeByRepo, repoPrefix)
}

// evictByScopeLocked 文件/仓库驱逐通用底层逻辑：先查范围内全部节点ID、批量删除关联边、最后删除节点；已持有写入锁
func (s *Store) evictByScopeLocked(selectIDs, deleteNodes *sql.Stmt, scope string) (int, int) {
	rows, err := selectIDs.Query(scope)
	if err != nil {
		panicOnFatal(err)
		return 0, 0
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return 0, 0
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		panicOnFatal(err)
		return 0, 0
	}
	_ = rows.Close()
	if len(ids) == 0 {
		return 0, 0
	}

	// Delete every edge touching one of these nodes. We run a single
	// DELETE per node id to avoid bumping into SQLite's bound-variable
	// limit on big batches; under the write lock this is a
	// straight-line walk.
	var edgesRemoved int
	for _, id := range ids {
		res, err := s.db.Exec(`DELETE FROM edges WHERE from_id = ? OR to_id = ?`, id, id)
		if err != nil {
			panicOnFatal(err)
			return 0, edgesRemoved
		}
		if n, err := res.RowsAffected(); err == nil {
			edgesRemoved += int(n)
		}
	}

	res, err := deleteNodes.Exec(scope)
	if err != nil {
		panicOnFatal(err)
		return 0, edgesRemoved
	}
	n, err := res.RowsAffected()
	if err != nil {
		panicOnFatal(err)
		return 0, edgesRemoved
	}
	return int(n), edgesRemoved
}

// -- reads ---------------------------------------------------------------

// GetNode 根据节点唯一ID查询单个节点，不存在返回nil
func (s *Store) GetNode(id string) *basetypes.Node {
	row := s.stmtGetNode.QueryRow(id)
	n, err := scanNode(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		panicOnFatal(err)
		return nil
	}
	return n
}

// GetNodeByQualName 通过完整限定名查询唯一节点，无匹配返回nil
func (s *Store) GetNodeByQualName(qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	row := s.stmtGetNodeByQual.QueryRow(qualName)
	n, err := scanNode(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		panicOnFatal(err)
		return nil
	}
	return n
}

// FindNodesByName 根据节点名称模糊匹配查询同名全部节点
func (s *Store) FindNodesByName(name string) []*basetypes.Node {
	return s.queryNodes(s.stmtFindByName, name)
}

// FindNodesByNameInRepo 在指定仓库内查询同名节点
func (s *Store) FindNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node {
	return s.queryNodes(s.stmtFindByNameInRepo, name, repoPrefix)
}

// GetFileNodes 查询单个文件内全部节点
func (s *Store) GetFileNodes(filePath string) []*basetypes.Node {
	return s.queryNodes(s.stmtFileNodes, filePath)
}

// GetRepoNodes 查询指定仓库下全部节点
func (s *Store) GetRepoNodes(repoPrefix string) []*basetypes.Node {
	return s.queryNodes(s.stmtRepoNodes, repoPrefix)
}

// AllNodes 查询库内全部节点，全表扫描
func (s *Store) AllNodes() []*basetypes.Node {
	return s.queryNodes(s.stmtAllNodes)
}

// queryNodes 通用节点查询封装：接收预处理语句与参数，扫描全部行组装节点切片返回
func (s *Store) queryNodes(stmt *sql.Stmt, args ...any) []*basetypes.Node {
	rows, err := stmt.Query(args...)
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, n)
	}
	return out
}

// GetOutEdges 查询节点全部出边
func (s *Store) GetOutEdges(nodeID string) []*basetypes.Edge {
	return s.queryEdges(s.stmtOutEdges, nodeID)
}

// GetInEdges 查询节点全部入边
func (s *Store) GetInEdges(nodeID string) []*basetypes.Edge {
	return s.queryEdges(s.stmtInEdges, nodeID)
}

// AllEdges 查询库内全部关联边，全表扫描
func (s *Store) AllEdges() []*basetypes.Edge {
	return s.queryEdges(s.stmtAllEdges)
}

// GetRepoEdges 查询指定仓库全部边，通过节点仓库前缀JOIN一次性查询，替代循环单节点查询大幅提升仓库统计速度
func (s *Store) GetRepoEdges(repoPrefix string) []*basetypes.Edge {
	if repoPrefix == "" {
		return nil
	}
	return s.queryEdges(s.stmtRepoEdges, repoPrefix)
}

// queryEdges 通用边查询封装，接收预处理语句与参数，扫描行组装边切片
func (s *Store) queryEdges(stmt *sql.Stmt, args ...any) []*basetypes.Edge {
	rows, err := stmt.Query(args...)
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, e)
	}
	return out
}

// -- counts and stats -----------------------------------------------------

// NodeCount 全库节点总数量统计
func (s *Store) NodeCount() int {
	var n int
	if err := s.stmtNodeCount.QueryRow().Scan(&n); err != nil {
		panicOnFatal(err)
		return 0
	}
	return n
}

// EdgeCount 全库关联边总数量统计
func (s *Store) EdgeCount() int {
	var n int
	if err := s.stmtEdgeCount.QueryRow().Scan(&n); err != nil {
		panicOnFatal(err)
		return 0
	}
	return n
}

// Stats 获取全库整体统计指标：总节点、总边、按类型分布、按语言分布
func (s *Store) Stats() graph_store.GraphStats {
	st := graph_store.GraphStats{
		ByKind:     map[string]int{},
		ByLanguage: map[string]int{},
	}
	st.TotalNodes = s.NodeCount()
	st.TotalEdges = s.EdgeCount()

	rows, err := s.stmtStatsByKind.Query()
	if err != nil {
		panicOnFatal(err)
		return st
	}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return st
		}
		st.ByKind[kind] = n
	}
	_ = rows.Close()

	rows, err = s.stmtStatsByLanguage.Query()
	if err != nil {
		panicOnFatal(err)
		return st
	}
	for rows.Next() {
		var lang string
		var n int
		if err := rows.Scan(&lang, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return st
		}
		st.ByLanguage[lang] = n
	}
	_ = rows.Close()
	return st
}

// RepoStats 获取所有仓库维度细分统计数据：每个仓库总节点、总边、类型分布、语言分布
func (s *Store) RepoStats() map[string]graph_store.GraphStats {
	out := map[string]graph_store.GraphStats{}
	rows, err := s.stmtRepoStatsNodes.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo, kind, lang string
		var n int
		if err := rows.Scan(&repo, &kind, &lang, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		st, ok := out[repo]
		if !ok {
			st = graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
		}
		st.TotalNodes += n
		st.ByKind[kind] += n
		st.ByLanguage[lang] += n
		out[repo] = st
	}
	_ = rows.Close()

	rows, err = s.stmtRepoStatsEdges.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		st, ok := out[repo]
		if !ok {
			st = graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
		}
		st.TotalEdges = n
		out[repo] = st
	}
	_ = rows.Close()
	return out
}

// RepoPrefixes 查询所有存在的仓库前缀列表，过滤空前缀
func (s *Store) RepoPrefixes() []string {
	rows, err := s.stmtRepoPrefixes.Query()
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, p)
	}
	return out
}

// -- provenance verification ---------------------------------------------

// EdgeIdentityRevisions 返回进程内边溯源变更计数器数值
func (s *Store) EdgeIdentityRevisions() int {
	return int(s.edgeIdentityRevs.Load())
}

// VerifyEdgeIdentities SQL存储空实现：单条边仅一行数据，天然满足双向邻接表指针一致性约束，无需校验遍历
func (s *Store) VerifyEdgeIdentities() error { return nil }

// -- memory estimation (advisory) ----------------------------------------

// perRowByteEstimate is a deliberately rough per-row byte cost --
// the disk backend doesn't have an in-memory footprint to report, so
// the contract (per Store interface comment) is "return what you can
// compute and callers treat the result as advisory". The conformance
// test only checks NodeCount.
const (
	perNodeByteEstimate = 256
	perEdgeByteEstimate = 128
)

// RepoMemoryEstimate 估算单个仓库占用内存参考值，基于单节点/单边固定字节估算
func (s *Store) RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate {
	var est estimate.RepoMemoryEstimate
	var n, e int
	if err := s.stmtRepoNodeCount.QueryRow(repoPrefix).Scan(&n); err != nil {
		panicOnFatal(err)
		return est
	}
	if err := s.stmtRepoEdgeCount.QueryRow(repoPrefix).Scan(&e); err != nil {
		panicOnFatal(err)
		return est
	}
	est.NodeCount = n
	est.EdgeCount = e
	est.NodeBytes = uint64(n) * perNodeByteEstimate
	est.EdgeBytes = uint64(e) * perEdgeByteEstimate
	return est
}

// AllRepoMemoryEstimates 批量获取所有仓库内存占用估算
func (s *Store) AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate {
	out := map[string]estimate.RepoMemoryEstimate{}
	rows, err := s.stmtAllRepoCountsNodes.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		est := out[repo]
		est.NodeCount = n
		est.NodeBytes = uint64(n) * perNodeByteEstimate
		out[repo] = est
	}
	_ = rows.Close()

	rows, err = s.stmtAllRepoCountsEdges.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		est := out[repo]
		est.EdgeCount = n
		est.EdgeBytes = uint64(n) * perEdgeByteEstimate
		out[repo] = est
	}
	_ = rows.Close()
	return out
}

// -- helpers --------------------------------------------------------------

// panicOnFatal 致命存储错误统一处理：忽略无结果ErrNoRows，其余不可恢复数据库错误直接panic；
// Store接口无错误返回通道，严重故障不可静默吞掉
func panicOnFatal(err error) {
	if err == nil {
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	panic(fmt.Errorf("graph_sqlite: %w", err))
}

// -- predicate-shaped reads ---------------------------------------------
//
// Each method runs one indexed SELECT and streams rows back via the
// iter.Seq[T] yield callback. Stops cleanly when yield returns false.
// Heavier than the equivalent bolt path (sql parsing + driver row
// materialisation) but cuts the resolver's wasted full-table scans
// down to "match-only" cardinality, which is the whole point.

// All three predicate iterators here MATERIALISE the query result
// into a slice before yielding, then iterate the slice. This avoids
// a deadlock peculiar to the SQLite backend's single-connection
// pool: a streaming rows-cursor holds THE connection, and any
// callback in the yield body that re-enters the store (e.g. GetNode
// to resolve an edge's caller) blocks forever waiting on the same
// connection. Materialise-then-yield releases the connection before
// the body runs, so re-entrant store calls work.
//
// The "predicate-shaped" win still holds: the indexed SELECT only
// fetches matching rows, not the whole table. We give up streaming
// memory savings (we still build a Go slice of *Edge / *Node) but
// keep the structural advantage that the row count flowing through
// scanEdge is proportional to the result, not the table.

// EdgesByKind 按边类型迭代所有匹配边，先全量加载结果切片再迭代释放数据库连接，防止回调内查询死锁
func (s *Store) EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		out := s.queryEdgesSQL(`
SELECT from_id, to_id, kind, file_path, line, confidence, confidence_label, origin, tier, cross_repo, meta
FROM edges WHERE kind = ?`, string(kind))
		for _, e := range out {
			if !yield(e) {
				return
			}
		}
	}
}

// NodesByKind 按节点类型迭代匹配节点，预加载结果切片避免连接死锁
func (s *Store) NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		out := s.queryNodesSQL(`SELECT `+lookupNodeCols+` FROM nodes WHERE kind = ?`, string(kind))
		for _, n := range out {
			if !yield(n) {
				return
			}
		}
	}
}

// EdgesWithUnresolvedTarget 产出所有目标节点为未解析占位桩的关联边，兼容两种未解析ID格式：
// 1. 纯占位格式 `unresolved::X`：利用to_id B树索引做半开区间范围扫描，直接定位连续的占位边分片，查询效率极高
// 2. 多仓库复合格式 `<repo>::unresolved::X`：使用LIKE模糊匹配；由于整体未解析边数量很少，扫描开销可忽略
// 该查询逻辑与 graph.IsUnresolvedTarget 工具函数两种判断格式完全对齐
func (s *Store) EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		out := s.queryEdgesSQL(`
SELECT from_id, to_id, kind, file_path, line, confidence, confidence_label, origin, tier, cross_repo, meta
FROM edges WHERE (to_id >= 'unresolved::' AND to_id < 'unresolved:;') OR to_id LIKE '%::unresolved::%'`)
		for _, e := range out {
			if !yield(e) {
				return
			}
		}
	}
}

// queryEdgesSQL 执行边结构的SQL查询，将查询结果完整加载到切片后关闭游标再返回；
// 提前释放底层数据库连接，保证迭代回调内部可以嵌套调用存储接口，不会因连接池仅单连接而死锁。
// 配套已有接收预处理语句的 queryEdges 工具函数，本方法接收原生SQL字符串，供各类条件迭代器传入内联查询语句使用。
func (s *Store) queryEdgesSQL(q string, args ...any) []*basetypes.Edge {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil || e == nil {
			continue
		}
		out = append(out, e)
	}
	return out
}

// queryNodesSQL 是 queryEdgesSQL 的配套函数，专门用于执行节点类型的原生SQL查询
func (s *Store) queryNodesSQL(q string, args ...any) []*basetypes.Node {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil || n == nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

// lookupChunkSize 限制单条SQL IN查询的参数数量上限
// 新版SQLite默认配置 SQLITE_MAX_VARIABLE_NUMBER 为32766；
// 本常量设置远低于该阈值，保证执行计划稳定，同时避免超长参数列表导致解析异常
const lookupChunkSize = 5000

// GetNodesByIDs 将N条单ID单点查询合并为向上取整(N/lookupChunkSize)条IN批量查询，SQL形如 `SELECT … FROM nodes WHERE id IN (?, ?, …)`
// 大规模解析流程会数十万次调用该接口；分片批量查询可将原本数百秒耗时压缩至数秒级别。
// 内部先对输入ID去重、过滤空ID，再分片执行IN查询，最终返回ID到节点的映射字典。
func (s *Store) GetNodesByIDs(ids []string) map[string]*basetypes.Node {
	if len(ids) == 0 {
		return nil
	}
	// Dedupe + skip empty up front to keep the chunk loop honest.
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	out := make(map[string]*basetypes.Node, len(uniq))
	const nodeCols = lookupNodeCols
	for i := 0; i < len(uniq); i += lookupChunkSize {
		end := minInt(i+lookupChunkSize, len(uniq))
		chunk := uniq[i:end]
		placeholders := strings.Repeat(",?", len(chunk))[1:]
		q := `SELECT ` + nodeCols + ` FROM nodes WHERE id IN (` + placeholders + `)`
		args := make([]any, len(chunk))
		for j, id := range chunk {
			args[j] = id
		}
		for _, n := range s.queryNodesSQL(q, args...) {
			if n != nil {
				out[n.ID] = n
			}
		}
	}
	return out
}

// FindNodesByNames 将N次单名称FindNodesByName循环查询合并为IN批量查询，在Go内存中按名称分组归集结果。
// name字段建有索引，查询为索引定点扫描；对外返回的映射结构与循环调用FindNodesByName手动组装结果完全一致
func (s *Store) FindNodesByNames(names []string) map[string][]*basetypes.Node {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names))
	uniq := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		uniq = append(uniq, name)
	}
	out := make(map[string][]*basetypes.Node, len(uniq))
	const nodeCols = lookupNodeCols
	for i := 0; i < len(uniq); i += lookupChunkSize {
		end := minInt(i+lookupChunkSize, len(uniq))
		chunk := uniq[i:end]
		placeholders := strings.Repeat(",?", len(chunk))[1:]
		q := `SELECT ` + nodeCols + ` FROM nodes WHERE name IN (` + placeholders + `)`
		args := make([]any, len(chunk))
		for j, name := range chunk {
			args[j] = name
		}
		for _, n := range s.queryNodesSQL(q, args...) {
			if n == nil {
				continue
			}
			out[n.Name] = append(out[n.Name], n)
		}
	}
	return out
}

// BeginBulkLoad 进入批量写入模式，SQLite后端无特殊处理，空实现
func (s *Store) BeginBulkLoad() {}

// FlushBulk 退出批量写入模式，SQLite后端无特殊刷盘逻辑，直接返回nil
func (s *Store) FlushBulk() error { return nil }

// -- BulkLoader implementation -------------------------------------------
// 编译期静态断言：*Store 实现 graph_store.BulkLoader 批量加载接口
// SQLite的AddBatch本身已按分片单事务执行，同时解析器批量修改API(ReindexEdges、SetEdgeProvenanceBatch)均做了性能分摊优化；
// 此处BulkLoad相关钩子仅作为标记占位，作用是让索引器切换至内存临时图执行解析：
// 解析与后置处理全部在纳秒级延迟的内存图完成，最终仅一次AddBatch将完整解析结果落地写入SQLite。
var _ graph_store.BulkLoader = (*Store)(nil)
