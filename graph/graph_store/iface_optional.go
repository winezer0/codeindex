package graph_store

import (
	"iter"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// BackendResolver 是可选接口，后端服务可选择实现该接口。
// 作用：将解析器中可批量处理的任务，完全交由后端引擎内部执行
// （在磁盘存储层完成单次服务端批量更新），
// 避免每一条解析判断逻辑都往返调用 Go 层。
//
// 执行顺序至关重要：靠前的规则优先级、解析精准度高于靠后规则。
// 调度入口 ResolveAllBulk 会严格按照下方定义顺序依次执行规则。
// 举例：文件内调用会优先绑定当前文件内的声明，
// 而非等到全局唯一名称阶段，错误绑定仓库内其他同名符号。
//
// 每个方法返回当前规则已处理/消解的待解析边数量。
// 未实现的接口方法统一返回 (0, nil)，调度器会直接跳过并执行下一条规则。
// 执行报错均按非致命错误处理：调度器打印日志后继续执行后续规则；
// Go 层解析器会接手处理批量阶段未完成解析的剩余边。
type BackendResolver interface {
	// ResolveSameFile：解析**同文件**未命名引用
	// 场景：待解析名称的目标符号与调用方位于同一个源码文件。
	// 解析精度最高：同文件声明几乎不会产生歧义。
	ResolveSameFile() (resolved int, err error)

	// ResolveSamePackage：解析**同包**引用
	// 场景：待解析名称的目标符号与调用方位于同一目录（Go 包）。
	// 要求仓库前缀一致，保证规则仅在单个代码仓库内生效。
	ResolveSamePackage() (resolved int, err error)

	// ResolveImportAware：解析**基于导入关系**的引用
	// 场景：调用方文件显式导入目标文件 F，目标符号位于文件 F 中。
	// 依赖导入关系邻接表 EdgeImports 完成关联匹配。
	ResolveImportAware() (resolved int, err error)

	// ResolveRelativeImports：解析**相对路径导入**（Python/Dart 等语言）
	// 场景：Python 相对路径 pyrel::<stem>、Dart 相对 URI 占位节点，
	// 重定向匹配对应文件类型节点（例如 Python 匹配 <stem>.py 或 <stem>/__init__.py）。
	// 参数 lang：指定语言类型；传空字符串则依次执行所有支持的语言规则。
	ResolveRelativeImports(lang string) (resolved int, err error)

	// ResolveCrossRepo：解析**跨仓库引用**
	// 场景：全局仅有一个跨仓库节点匹配当前名称。
	// 解析精度低于同仓库规则；解析完成后会将边标记为 cross_repo = true。
	ResolveCrossRepo() (resolved int, err error)

	// ResolveUniqueNames：解析**全局唯一名称**（兜底规则）
	// 场景：整张图中仅有一个节点拥有该名称。
	// 解析精度最低，作为最终兜底逻辑；
	// 必须在同文件、同包、导入关联等高精度规则执行完毕后再运行。
	ResolveUniqueNames() (resolved int, err error)

	// ResolveExternalCallStubs：解析**外部调用占位节点**
	// 作用：为所有 external::* 类型的边补充对应的目标节点行，
	// 等价于 Go 层原有 SynthesizeExternalCalls 逻辑。
	// 解析完成后，将指向有效占位节点的边标记为 ast_resolved（语法树已解析）。
	ResolveExternalCallStubs() (resolved int, err error)

	// ResolveAllBulk：批量解析总入口
	// 按**解析精度从高到低**依次执行所有可批量处理的规则，
	// 返回所有规则累计解析完成的边总数。
	// 后端默认实现需串行串联上方所有方法；
	// 外部调用方统一使用该方法作为解析器唯一入口。
	ResolveAllBulk() (totalResolved int, err error)
}

// BulkLoader 是可选接口，后端存储可按需实现。
// 该接口提供高吞吐冷加载快速通道，规避单次调用的查询开销。
// 索引器冷启动解析阶段会产生约 2000 次细碎的 AddBatch 批量写入调用；
// 若后端每次 AddBatch 都要走查询解析、跨层往返，单次调用开销会占据绝大部分运行耗时。
// BulkLoader 允许索引器在解析循环首尾分别调用 BeginBulkLoad / FlushBulk：
// 区间内的所有 AddBatch 会先在内存缓存数据行，最终由 FlushBulk 调用后端原生批量写入能力统一提交。
//
// 接口使用约定：
//
//  1. BeginBulkLoad 允许在**非空存储**上调用。
//     冷启动解析阶段一般在空存储上开启批量加载；但后续流程（典型如契约处理阶段，
//     在解析完成后追加数百条契约节点/边）也会在已有数据的后端中再次进入批量区间。
//     FlushBulk 基于主键合并（MERGE-on-primary-key）执行原生批量提交，
//     因此追加与现有数据 ID 相同的行不会产生重复数据。
//
//  2. 在 BeginBulkLoad 与 FlushBulk 区间内，调用方**仅允许使用 AddBatch 执行写入**。
//     各类读取接口（GetNode、AllEdges、EdgesByKind 等）仅能读取后端已落地的持久数据，
//     通常无法读到内存中未刷盘的缓存数据。
//     解析器必须在 FlushBulk 执行完成后再启动运行。
//
//  3. FlushBulk 会提交自 BeginBulkLoad 开始所有缓存的数据，
//     执行完毕后后端恢复为普通单条/单批次写入模式。
//     执行出错时，存储最终状态由各后端自行定义。
//
//  4. 连续两次调用 BeginBulkLoad 而未执行 FlushBulk，
//     或无前置 BeginBulkLoad 直接调用 FlushBulk，均属于代码使用错误；
//     后端可直接触发 panic 终止运行。
//
// 内存版 *Graph 未实现该接口：其本身单条调用性能已达最优，无需额外批量优化。
// bbolt、SQLite 等数据库也选择不实现：这类组件内部已通过分块事务、预编译语句
// 抹平了单次调用开销。
// 本接口设计为**可选启用**，索引器可通过类型断言判断后端是否支持，
// 不支持则自动降级为原有逐批次写入逻辑，保证行为统一。
type BulkLoader interface {
	// BeginBulkLoad 开启批量加载模式，进入内存缓存写入阶段
	BeginBulkLoad()
	// FlushBulk 刷新并提交所有缓存数据，退出批量模式；执行失败返回错误
	FlushBulk() error
}

// SymbolHit 表示单条全文检索结果：包含匹配到的节点 ID，
// 以及后端评分器计算出的相关度分值（磁盘全文检索默认使用 BM25 算法）。
// 分值越高，代表匹配相关度越高。
type SymbolHit struct {
	NodeID string  // 匹配节点唯一标识
	Score  float64 // 相关度评分
}

// SymbolFTSItem 是批量更新全文索引接口 BulkUpsertSymbolFTS 的单条入参载体：
// 存储节点 ID 以及该节点完成分词后的文本内容。
// 该结构体可复用，索引器只需提前预分配一个切片，
// 后端遍历处理时也无需为每个元素额外创建包装对象，减少内存分配开销。
type SymbolFTSItem struct {
	NodeID string // 节点唯一标识
	Tokens string // 已分词的文本串
}

// SymbolSearcher 为可选接口，后端存储可按需实现。
// 该接口对外提供引擎原生的代码符号名称全文检索能力。
// 当底层存储实现此接口时，服务端的符号搜索链路会直接复用后端全文检索（FTS），
// 不再在进程内额外搭建独立的 Bleve/BM25 索引。
// 对于 VS Code 量级的代码仓库，可节省约 100MB 堆内存，
// 同时让搜索耗时与图数据查询保持在同一调用域内。
//
// 接口使用约定：
//
//  1. UpsertSymbolFTS：增量索引场景使用的单条写入接口。
//     存储层自行选择持久化已分词文本的方案（附属表、全文检索字段、内置索引等）。
//     分词逻辑统一由 internal/search.tokenize 生成，
//     保证驼峰命名、下划线命名、路径分隔符等分词规则，与现有 BM25 索引语料规范完全一致。
//
//  2. BulkUpsertSymbolFTS：索引器影子切换落盘阶段使用的冷启动批量快速通道。
//     实现方**必须**使用后端原生批量能力，
//     避免 60 万节点规模的仓库产生逐行查询解析开销。
//     该接口基于节点 ID 实现幂等：重复传入相同节点数据会直接原地覆盖。
//
//     repoPrefix 为仓库命名空间标识：
//     写入新数据前，存储仅清空当前前缀所属的旧数据，
//     保证多仓库共用同一存储时，彼此的全文检索语料不会相互覆盖。
//     前缀为空代表**单仓库模式**，会清空全量历史数据（兼容旧版逻辑）。
//
//  3. BuildSymbolIndex：批量解析阶段结束后，执行索引收尾构建操作。
//     若后端全文索引支持写入自动更新，该接口仅冷启动时执行一次空调用；
//     若后端需要手动触发索引构建，则在此完成核心索引生成工作。
//     接口具备幂等性，可重复调用。
//
//  4. SearchSymbols：执行符号检索，返回按评分降序排列的结果集。
//     入参为用户原始查询字符串，后端需使用和建索引完全一致的分词逻辑
//     （通常调用 internal/search.tokenize 处理后再执行检索）。
//
// 5. 资源释放：生命周期由 graph.Store.Close 统一管理，本接口不单独提供销毁方法。
type SymbolSearcher interface {
	// 单条更新符号全文索引，用于增量索引场景
	UpsertSymbolFTS(nodeID, tokens string) error

	// 批量更新符号全文索引，冷启动全量索引专用
	BulkUpsertSymbolFTS(repoPrefix string, items []SymbolFTSItem) error

	// 收尾构建/优化全文索引
	BuildSymbolIndex() error

	// 执行符号全文检索，按相关度分数降序返回结果
	SearchSymbols(query string, limit int) ([]SymbolHit, error)
}

// SymbolBundle 是一轮检索返回的**重排聚合结果包**：
// 包含匹配节点、BM25 相关度分数，以及重排链路所需的入边、出边数据。
// 若后端可在单次引擎往返中组装该完整数据，可实现 SymbolBundleSearcher 接口；
// 后端不支持时，调用方自动降级为：先调用 SymbolSearcher 检索 + 按ID查节点 + 批量查入/出边。
//
// 多轮拉取（主检索 + 结果扩展）场景下，同一节点可能在多个结果包中重复出现。
// 由调用方根据节点ID做去重，以此简化单次返回数据结构；
// 引擎端也可合并多轮结果为统一重排候选集，避免重复拉取边数据——
// 重复出现的节点已携带完整边信息。
type SymbolBundle struct {
	Node     *basetypes.Node   // 匹配到的节点完整数据
	Score    float64           // BM25 相关度评分
	InEdges  []*basetypes.Edge // 该节点所有入边
	OutEdges []*basetypes.Edge // 该节点所有出边
}

// SymbolBundleSearcher 可选接口，后端可按需实现。
// 作用：将符号搜索热点链路里原本三次独立 cgo 跨语言调用
// （全文检索 + 按ID查节点 + 重排前置批量拉取入/出边）
// 合并为**单次后端聚合调用**，大幅减少交互开销。
//
// 内部执行逻辑：
// 1. 全文检索得到（节点ID，评分）列表
// 2. 基于同一批ID，一次性批量加载节点、批量拉取入边、批量拉取出边
// 3. 组装成完整 SymbolBundle 结果返回
//
// 未实现该接口的后端，仍通过原有 SymbolSearcher 提供检索能力；
// 调用方自动降级为分步调用，承担多次 cgo 往返开销。
// 该接口仅做**只读查询**，写入操作仍统一使用 SymbolSearcher 中的
// UpsertSymbolFTS / BulkUpsertSymbolFTS。
type SymbolBundleSearcher interface {
	// 聚合检索：一次调用返回带节点、分数、全量入/出边的完整结果包
	SearchSymbolBundles(query string, limit int) ([]SymbolBundle, error)
}

// VectorItem 是批量写入向量接口 BulkUpsertEmbeddings 的单条数据载体：
// 包含节点 ID 与对应向量数据。向量长度必须和 BuildVectorIndex 声明的向量维度保持一致；
// 底层使用定长向量字段的后端，会拒绝维度不匹配的写入请求。
type VectorItem struct {
	NodeID string    // 节点唯一标识
	Vec    []float32 // 向量数组
}

// VectorHit 单条近似最近邻（ANN）检索结果：
// 匹配节点 ID + 该节点向量与查询向量的距离（后端默认使用余弦距离）。
// 距离越小，代表向量相似度越高。
// 若调用方需要取值在 [0,1] 区间的相似度分数，可通过公式 1 - 距离 换算余弦相似度。
type VectorHit struct {
	NodeID   string  // 匹配节点ID
	Distance float64 // 向量距离
}

// VectorSearcher 可选接口，后端可按需实现。
// 该接口对外提供引擎原生 HNSW 向量索引能力，用于代码符号向量检索。
// 当底层存储实现此接口时，服务端语义搜索链路会直接复用后端原生 ANN 索引，
// 不再在进程内独立维护一套 HNSW 向量索引，大幅节省堆内存。
// 以 VS Code 量级仓库举例：384维向量、共66.3万个符号，可节省约 1GB 内存。
//
// 更大优势：向量近邻查询与图遍历可合并为单次服务端往返调用。
// 例如：先通过向量检索拿到相似符号，再直接关联查询其调用方、限定仓库范围、排除测试代码，
// 整套逻辑在引擎内部串联完成。
//
// 原有进程内 HNSW 方案需要 3 次往返：
// 向量检索 → 解析节点ID → 查询图数据 → Go 层过滤；
// 基于 VectorSearcher 可整合成一条引擎内部流水线，仅一次调用。
//
// 接口使用约定：
//
//  1. UpsertEmbedding：单条向量写入接口，用于增量索引。
//     单个文件向量发生变更时，逐条更新对应节点向量。
//
//  2. BulkUpsertEmbeddings：冷启动全量索引的批量快速通道，
//     供索引器向量生成阶段使用。实现方必须启用后端原生批量能力，
//     避免60万级向量数据集产生逐行解析开销。
//     接口基于节点ID实现幂等，重复写入相同节点会原地覆盖数据。
//
//  3. BuildVectorIndex：向量数据批量导入完成后，构建并固化 HNSW 索引。
//     入参 dim 声明向量维度；使用定长字段的后端，会在首次调用时延迟创建存储表结构。
//     维度相同时可重复调用，具备幂等性。
//
//  4. SimilarTo：执行近似最近邻检索（ANN）。
//     传入查询向量，返回距离由近到远排序的 Top-N 结果。
//
//  5. GetEmbeddings：批量读取指定节点ID对应的原始向量数据。
//     该接口不做打分、排序，仅返回原始向量，
//     供上层重排精排阶段重新计算精准余弦相似度。
//     无向量数据的节点不会出现在返回映射表中（不返回错误）；
//     入参为空切片时，直接返回空映射。
//
// 6. 资源释放：由顶层 graph.Store.Close 统一管理，本接口不单独提供销毁方法。
type VectorSearcher interface {
	// 单条更新节点向量，用于增量场景
	UpsertEmbedding(nodeID string, vec []float32) error

	// 批量写入向量，冷启动全量导入专用
	BulkUpsertEmbeddings(items []VectorItem) error

	// 构建/初始化 HNSW 向量索引，指定向量维度
	BuildVectorIndex(dims int) error

	// 向量相似度检索，返回距离升序排列的结果
	SimilarTo(vec []float32, limit int) ([]VectorHit, error)

	// 批量读取原始向量数据，返回 ID-向量 映射表
	GetEmbeddings(ids []string) map[string][]float32
}

// PageRankOpts 用于调优 PageRank 计算参数。零值表示使用后端默认值——
// 仅在确实需要覆盖时才设置字段，这样后端可以使用自身并行优化的默认值，
// 而无需调用方猜测常量配置。
//
// NodeKinds / EdgeKinds 用于限定算法运行的**投影子图**范围。
// 空值代表“所有类型”——算法将在全图上执行。
// 非空过滤条件会被转换为投影图断言（例如 n.kind = "function"）。
type PageRankOpts struct {
	NodeKinds     []basetypes.NodeKind // 限定参与计算的节点类型
	EdgeKinds     []basetypes.EdgeKind // 限定参与计算的边类型
	DampingFactor float64              // 阻尼系数（随机游走继续跳转的概率，常见默认 0.85）
	MaxIterations int                  // 最大迭代次数
	Tolerance     float64              // 收敛容差（迭代停止条件）
	Limit         int                  // 返回结果数量限制；0=返回所有排序后的节点
}

// PageRankHit 是 PageRank 输出的单条结果：节点 ID + 其排名分数。
// 结果按分数**降序**返回。
type PageRankHit struct {
	NodeID string  // 节点唯一标识
	Rank   float64 // PageRank 排名分数
}

// PageRanker 可选接口，后端可按需实现，用于暴露引擎原生的 PageRank 中心性计算能力。
// 当存储实现此接口时，服务端的热点/权威排序链路将使用后端并行实现，
// 而非在进程内计算度中心性。
//
// 引擎原生 PageRank 与基于度的热点分析器有本质区别：
// 随机游走权威权重会识别**稀有但高影响力**的节点，而度计数会忽略这类节点
// （例如：被所有业务层调用的低入度 API，排名会高于高入度的测试工具函数）。
//
// 接口约定：
//
//   - PageRank 在**投影子图**上执行算法，并按排名降序返回结果。
//     投影图随每次调用创建和销毁——调用方无需直接管理 PROJECT_GRAPH 生命周期。
//
//   - 分数经过归一化，全图分数总和为 1。
//     调用方应关注**相对排序**，而非绝对分数值。
//
//   - 资源释放由 graph.Store.Close 统一管理。
type PageRanker interface {
	PageRank(opts PageRankOpts) ([]PageRankHit, error)
}

// BundleFingerprintSink 为可选接口，后端可按需实现。
// 用于接收**权威的包维度内容指纹映射表**，配合 SearchSymbolBundles 结果缓存做失效管理。
// 每次分析流程执行完成后，服务端会基于当前实时图数据生成最新指纹，并调用该接口下发。
// 后端收到指纹后，主动淘汰对应包指纹已发生变更的缓存结果，保留未变动的缓存继续使用。
// 本身没有结果包缓存能力的后端，无需实现此接口；
// 服务端通过类型断言判断接口是否存在，未实现则直接空执行。
//
// 入参 fps 以包标识为键：对应代码包所在目录路径。
// 多仓库场景下会携带仓库前缀（与存储内节点文件路径规则保持一致）。
// 指纹计算必须**关联图边信息**：融合当前包下所有节点，以及与这些节点相连的全部边。
// 只要跨文件关联边发生变化，就会触发对应结果包缓存失效。
type BundleFingerprintSink interface {
	// 设置包指纹映射，用于驱动符号聚合结果缓存的过期淘汰
	SetBundleFingerprints(fps map[string]uint64)
}

// CommunityOpts 用于配置基于投影子图的 Louvain 社区发现算法参数。
// 字段使用零值时，自动采用后端默认配置（最大阶段数=20，最大迭代数=20）。
// NodeKinds、EdgeKinds 用于过滤生成投影子图；过滤条件为空则在全图上执行计算。
type CommunityOpts struct {
	NodeKinds     []basetypes.NodeKind // 限定参与计算的节点类型
	EdgeKinds     []basetypes.EdgeKind // 限定参与计算的边类型
	MaxPhases     int                  // 算法最大阶段数
	MaxIterations int                  // 单阶段最大迭代次数
}

// CommunityHit 是 Louvain 社区发现单条结果：节点 ID + 算法分配的社区编号。
// 拥有相同 CommunityID 的节点属于同一个社区；该数值仅作标识，
// 不保证多次运行结果编号保持一致。
type CommunityHit struct {
	NodeID      string // 节点唯一标识
	CommunityID int64  // 社区编号/标签
}

// CommunityDetector 可选接口，后端可按需实现，对外暴露引擎原生
// Louvain 社区发现能力。当存储实现该接口时，服务端分析模块
// other.DetectCommunitiesLouvain 会将图划分逻辑交由后端执行，
// 后续仍保留原有后置处理流程（标签消歧、枢纽节点识别、内聚度计算、父级分配等）。
//
// 接口约定：
//
//  1. Louvain 算法在指定投影子图上运行，返回每条节点对应的社区归属结果。
//     投影子图随单次调用临时创建、使用后自动销毁。
//
//  2. 后端原生实现**将边视为无向边**：即便原始投影边表是有向结构，
//     模块度分数也基于无向图计算。如果业务需要**有向图模块度**，
//     请使用进程内降级方案。
//
// 3. 资源释放由 graph.Store.Close 统一管理，本接口不单独提供销毁方法。
type CommunityDetector interface {
	Louvain(opts CommunityOpts) ([]CommunityHit, error)
}

// ComponentOpts 用于配置连通分量计算参数，算法在投影子图上执行。
// 字段使用零值时采用后端默认配置（最大迭代次数 = 100）。
// NodeKinds、EdgeKinds 用于过滤节点与边，限定计算范围。
type ComponentOpts struct {
	NodeKinds     []basetypes.NodeKind // 参与计算的节点类型过滤
	EdgeKinds     []basetypes.EdgeKind // 参与计算的边类型过滤
	MaxIterations int                  // 算法最大迭代次数
}

// ComponentHit 连通分量单条结果：节点 ID + 算法分配的分量编号。
// 编号相同的节点属于同一个连通分量，该编号仅作临时标识，无固定含义。
type ComponentHit struct {
	NodeID      string // 节点唯一标识
	ComponentID int64  // 连通分量编号
}

// ComponentFinder 可选接口，后端可按需实现，对外提供引擎原生
// 弱连通分量、强连通分量计算能力。
// 拆分为两个方法，对应两类不同业务场景：
//
//  1. WeaklyConnectedComponents（弱连通分量）：忽略边的方向，按无向图计算。
//     只要节点间可互相到达（不区分流向），就归为同一个分量。
//     常用于诊断：判断某个符号是否属于代码核心连通集群。
//
//  2. StronglyConnectedComponents（强连通分量）：严格遵循边的方向。
//     只有节点间**双向可达**才会划分为同一分量。
//     在调用图中，非平凡强连通分量（节点数 > 1）代表**循环递归/循环依赖环**。
//
// 后端实现该接口后，服务端连通性诊断、循环依赖检测
// （analyze kind=wcc / analyze kind=scc）会走后端原生逻辑；
// 未实现则自动降级使用进程内分析算法。
type ComponentFinder interface {
	// 计算弱连通分量
	WeaklyConnectedComponents(opts ComponentOpts) ([]ComponentHit, error)
	// 计算强连通分量
	StronglyConnectedComponents(opts ComponentOpts) ([]ComponentHit, error)
}

// KCoreOpts 用于配置 k-核分解计算。
// NodeKinds、EdgeKinds 用来过滤生成投影子图，限定计算范围。
// 该算法本身无额外运行参数，默认执行完整分解计算，所有节点都会得到对应的 k 度值。
type KCoreOpts struct {
	NodeKinds []basetypes.NodeKind // 参与计算的节点类型过滤
	EdgeKinds []basetypes.EdgeKind // 参与计算的边类型过滤
}

// KCoreHit 为 k-核分解单条结果：节点 ID + 该节点对应的最大 k 值。
// 计算规则：反复修剪度数小于 k 的节点后，节点仍能留存的最大 k 即为其 k 度。
// k 度代表节点在核心层级中的位置：数值越高，说明节点位于图中连接最密集的中心区域。
type KCoreHit struct {
	NodeID  string // 节点唯一标识
	KDegree int64  // 节点 k 度值
}

// KCorer 可选接口，后端可按需实现，对外提供引擎原生 k-核分解能力。
// 存储实现该接口后，服务端 `analyze kind=kcore` 分析链路会交由后端执行；
// 未实现则自动降级，使用进程内 other.ComputeKCore 完成计算。
//
// k-核用于挖掘图中密度最高的子图：
// 图的 k-核指满足「内部每个节点至少拥有 k 个邻接节点」的最大子图。
// 节点 k 度是该节点所能归属的最大 k-核层级。
// 典型用途：定位多层级核心枢纽、找出全体代码所依赖的底层基础架构代码。
type KCorer interface {
	// 执行 k-核分解，返回所有节点及其 k 度结果
	KCoreDecomposition(opts KCoreOpts) ([]KCoreHit, error)
}

// DeadCodeCandidator 为可选接口，后端可按需实现，用于在服务端侧计算待判定的死代码候选集合。
// Go 原生默认实现逻辑：other.FindDeadCode 会全量拉取所有节点 + 批量入边映射，
// 再在 Go 层完成过滤；针对磁盘存储后端，单次调用需处理约 130 万条边数据。
// 实现该接口的后端，可直接在查询引擎内部执行「不存在对应入边」过滤逻辑，
// 最终仅返回数百条真实死代码候选节点，完全省去“全量加载再循环过滤”的开销。
//
// 配置参数与上层 other.FindDeadCodeOptions 保持一致，保证接口语义对齐。
// 后端仅处理自身可高效支持的规则：节点类型、按节点类型划分的入边白名单。
// 文件路径、编译标签、通用命名排除规则仍保留在 Go 层处理，
// 这类逻辑依赖字符串解析，后端执行效率较低。
type DeadCodeCandidator interface {
	// DeadCodeCandidates 筛选符合条件的死代码候选节点：
	// 节点属于指定允许类型，且**没有对应规则内的有效入边**。
	// 入参 allowedInEdgeKinds 以节点类型为键，绑定该节点允许的入边类型白名单，
	// 后端会逐行匹配对应规则。
	// 若某类节点对应的入边白名单为空：代表**任意入边都视为有效引用**。
	DeadCodeCandidates(
		allowedNodeKinds []basetypes.NodeKind,
		allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind,
	) []*basetypes.Node
}

// IfaceImplementsRow 是 IfaceImplementsScanner 逐行返回的数据载体。
// 每一条记录对应一条 EdgeImplements 实现关系边：
// 边的目标节点为接口类型（KindInterface），且该接口节点包含 Meta["methods"] 方法元数据。
// TypeID：实现接口的具体类型（边的源节点）
// IfaceID：被实现的接口（边的目标节点）
// IfaceMeta：接口节点解析后的元数据字典，上层从中读取 methods 方法列表。
// 服务端会自动过滤掉无元数据的接口节点，不返回对应记录。
type IfaceImplementsRow struct {
	TypeID    string         // 实现类/类型节点ID
	IfaceID   string         // 接口节点ID
	IfaceMeta map[string]any // 接口元数据（包含方法列表）
}

// IfaceImplementsScanner 接口用于批量查询「类型实现接口」的完整数据集，
// 输出 (类型ID, 接口ID, 接口元数据) 组合记录。
// 仅筛选满足条件的 EdgeImplements 边：目标是接口节点、且接口带有 methods 方法元数据。
// 主要供死代码分析（other.FindDeadCode）使用：
// 判定逻辑：只要类型实现了某个接口，即便接口内方法无直接调用，也认定这些方法为活跃代码，不标记为死代码。
//
// 后端内部通过一次关联查询完成数据拼接；
// 若在 Go 层原生实现，则需要先全量拉取所有接口节点，再单独逐条查询实现关系边，多轮查询开销更大。
//
// 该接口为可选能力：后端未实现时，死代码分析会自动降级使用 Go 原生扫描逻辑。
type IfaceImplementsScanner interface {
	// 批量返回所有类型-接口实现关系记录
	IfaceImplementsRows() []IfaceImplementsRow
}

// NodeDegreeRow 是 NodeDegreeAggregator 返回的单条结果行。
// InCount：统计该节点**所有类型**的入边总数
// OutCount：统计该节点**所有类型**的出边总数
// UsageInCount：仅统计业务使用类入边（调用、引用、实例化、实现、继承、读写、测试等）
// 拆分三类统计值的原因：连通性健康分析既需要全量边总数（判断孤立节点、叶子节点），
// 也需要业务引用类边数量（在服务端完成零边节点分类逻辑）。
// 三类数据合并在一条结果中返回，可避免每个节点额外多一次 cgo 跨层调用。
type NodeDegreeRow struct {
	NodeID       string // 节点唯一标识
	InCount      int    // 全类型入边总数
	OutCount     int    // 全类型出边总数
	UsageInCount int    // 业务引用类入边数量
}

// NodeDegreeAggregator 可选接口，后端可按需实现。
// 用于在服务端统一计算每个节点的入边、出边、业务引用入边三类统计值。
// 原逻辑：other.GraphConnectivity 连通性分析需要依次调用
// g.GetInEdges、g.GetOutEdges、graph.ClassifyZeroEdge，
// 磁盘存储场景下会为每个节点完整加载三遍边数据，开销极大。
// 优化后：单次往返即可拿到全部三类计数，分析模块可直接判定
// 孤立节点、叶子节点、仅源节点、仅目标节点、链路断点等类型，
// 全程无需加载原始边结构体。
//
// 入参 usageKinds 必须与 graph.usageEdgeKinds 保持一致（零边判断所依赖的边类型集合）。
// 若 usageKinds 为空，UsageInCount 固定返回 0；
// 传入空节点ID切片时，接口直接返回 nil。
//
// 该接口为可选能力：后端未实现时，连通性分析自动降级为逐节点查询入边、出边的原有逻辑。
type NodeDegreeAggregator interface {
	// 批量计算指定节点集合的各类边计数
	NodeDegreeCounts(ids []string, usageKinds []basetypes.EdgeKind) []NodeDegreeRow
}

// NodeFanFanRow 是 NodeFanAggregator 返回的单条统计结果
// FanIn：统计指定边类型集合内的入边数量（入度）
// FanOut：统计指定边类型集合内的出边数量（出度）
// 调用方可自定义两类边规则，让该接口同时适配热点分析、健康评分等不同分析场景
type NodeFanRow struct {
	NodeID string // 节点唯一标识
	FanIn  int    // 自定义类型入边总数（入度）
	FanOut int    // 自定义类型出边总数（出度）
}

// NodeFanAggregator 可选接口，后端可按需实现
// 用于在服务端按指定边类型，批量计算每个节点的入度、出度。
// 主要供热点分析、健康评分模块使用，替代原全量加载所有边的旧逻辑。
// 以 gortex 工作区为例，原方案单次需加载约 50 万条边，是磁盘后端主要耗时点。
//
// 补充说明：调用/引用类边的跨节点关联计算，仍会使用 EdgesByKind 接口流式读取，
// 该方式不会一次性加载全量边集合。
//
// 规则约定：
// 1. 传入空节点 ID 列表，直接返回 nil；
// 2. 入边/出边类型列表为空时，对应计数固定返回 0；
// 3. 返回结果顺序不做保证。
//
// 接口为可选能力：后端未实现时，分析模块自动降级为全量遍历边集合的原有方案。
type NodeFanAggregator interface {
	// 批量计算指定节点的自定义类型入度、出度
	NodeFanCounts(ids []string, fanInKinds []basetypes.EdgeKind, fanOutKinds []basetypes.EdgeKind) []NodeFanRow
}

// FileImporterRow 是 FileImporters 接口返回的单条结果行。
// FromFile：发起导入的文件路径（调用方核心需要的结果）
// FromID / FromName / FromKind：描述这条导入关系边的源节点信息，
// 满足调用方除文件列表外的额外查询需求。
type FileImporterRow struct {
	FromFile string             // 导入方文件路径
	FromID   string             // 导入方节点ID
	FromName string             // 导入方节点名称
	FromKind basetypes.NodeKind // 导入方节点类型
}

// FileImporters 为可选接口，后端可按需实现。
// 用于快速查询：**哪些文件导入了指定文件**。
// 优化方案：单次后端往返即可拿到结果，替代 Go 层全量遍历所有边的旧逻辑。
//
// 原有问题：引用检测工具 check_references 频繁调用 AllEdges 全量加载边数据，
// 以 gortex 工作区为例，单次需加载约 28.6 万条边；
// 随后还要逐边查询源、目标节点，单次检测会产生数千次跨层往返，性能极差。
// 实现本接口后，由查询引擎内部完成关联匹配，仅返回符合条件的记录。
//
// 匹配规则与原有逻辑保持一致：
// 一条导入关系边（EdgeImports）命中的条件：
// 1. 边的目标节点文件路径等于查询路径；
// 2. 或边的目标节点ID等于查询路径（索引器用于文件级导入绑定的专用规则）。
//
// 同文件去重逻辑仍保留在 Go 上层处理，后端仅流式返回原始候选数据。
//
// 接口为可选能力：后端未实现时，引用检测逻辑自动降级为全量遍历边的原有方案。
type FileImporters interface {
	// 根据文件路径，批量查询所有导入该文件的文件及对应节点信息
	FileImporters(filePath string) []FileImporterRow
}

// InEdgeCounter 可选接口，后端可按需实现。
// 用于单次后端往返，批量统计指定边类型下，**各目标节点的入边数量**。
// 降级方案：在 Go 层遍历 AllEdges 全量边数据；磁盘后端会一次性加载所有边
// （gortex 工作区约 28.6 万条），再按目标节点分组统计。
// 优化方案：后端内部按边类型过滤并执行分组聚合，仅返回各节点统计值，
// 传输数据量大幅减少，同时避免 Go 侧逐行创建对象的内存开销。
//
// 主要用于未测试符号查询场景，统计调用、引用类入边并完成热度排名。
// 返回 map：键为节点 ID，值为匹配的入边总数。
// 无匹配入边的节点不会出现在结果中，调用方直接取值即可自动取零值。
//
// 可选能力：后端未实现时，自动降级为全量遍历边并分组统计的原有逻辑。
type InEdgeCounter interface {
	// 按指定边类型，批量统计所有节点的入边数量
	InEdgeCountsByKind(kinds []basetypes.EdgeKind) map[string]int
}

// NodesInFilesByKindFinder 可选接口，后端可按需实现。
// 用于单次后端查询：查询「指定文件列表内、指定类型的所有节点」。
// 降级方案：Go 层调用 AllNodes 加载全量节点表，再逐行过滤；
// 磁盘后端每次都会拉取整张节点表。
// 优化方案：后端直接按文件路径、节点类型做条件过滤，仅返回命中结果。
//
// 主要用于声明查找场景：基于三元组匹配得到的少量文件路径，
// 快速构建单文件内的包裹符号索引。
// gortex 工作区原逻辑需加载约 7 万条全量节点，最终仅保留数百条有效数据。
//
// 入参文件列表、节点类型列表任一为空，直接返回 nil，不会扫描全图。
//
// 可选能力：后端未实现时，自动降级为全量节点遍历过滤。
type NodesInFilesByKindFinder interface {
	// 根据文件路径、节点类型，查询对应节点集合
	NodesInFilesByKind(files []string, kinds []basetypes.NodeKind) []*basetypes.Node
}

// FileMtimeWriter 可选接口，后端可按需实现。
// 用于持久化每个文件的最后修改时间，供索引器判断是否需要执行增量重建索引。
// 将该状态数据从服务端本地 gob+gzip 快照迁移至统一后端存储后，
// 服务热重启时可直接从图数据所在的同一后端读取，无需维护第二套独立存储，
// 保证数据一致性。
//
// repoPrefix：索引器对应的仓库标识前缀；
// mtimes：以**仓库相对文件路径**为键、文件修改时间戳为值的映射，
// 与内存中索引器的 fileMtimes 结构保持一致。
// 传入空数据则不执行任何操作；单仓库部署场景允许 repoPrefix 为空。
type FileMtimeWriter interface {
	// 批量写入文件修改时间
	BulkSetFileMtimes(repoPrefix string, mtimes map[string]int64) error
}

// FileMtimeReader 对应 FileMtimeWriter 的读取接口。
// 根据仓库前缀读取已持久化的全量文件修改时间，返回全新映射表；
// 无数据时返回 nil。
// 服务预热阶段使用该接口加载时间数据，初始化仓库上下文，
// 替代原从 gob 快照读取的逻辑。
type FileMtimeReader interface {
	// 加载指定仓库的所有文件修改时间
	LoadFileMtimes(repoPrefix string) map[string]int64
}

// FileMtimeReplacer 可选接口：全量替换仓库的文件修改时间集合。
// 会先清空该仓库前缀下历史旧数据，再写入新全集，自动移除已被删除的文件记录。
// 全量索引流程会调用该接口，清理上一轮索引后已删除的文件残留数据。
//
// 若后端仅实现增量写入接口 FileMtimeWriter，旧删除文件记录会一直残留；
// 热重启时索引校验会将残留记录判定为“幽灵删除”，反复触发全量重扫描，无法收敛。
// 传入空数据时不执行操作，**禁止用空快照清空整个仓库的时间记录**。
type FileMtimeReplacer interface {
	// 全量替换指定仓库的文件修改时间（自动清理失效旧数据）
	ReplaceFileMtimes(repoPrefix string, mtimes map[string]int64) error
}

// FileMtimeDeleter 可选接口：按文件路径精准删除单条/多条文件时间记录。
// 增量索引、文件监听流程中，当本地文件被删除时调用该接口，
// 让持久化数据与当前真实图数据保持同步，是 FileMtimeReplacer 按单文件粒度的补充能力。
// 传入空路径列表则不执行任何操作。
type FileMtimeDeleter interface {
	// 批量删除指定文件的修改时间记录
	DeleteFileMtimes(repoPrefix string, paths []string) error
}

// EdgePersister 可选接口，后端可按需实现。
// 用于持久化图中**已有边**的可变属性字段：置信度、置信度标签、来源、层级、元数据。
// 边通过完整逻辑主键唯一定位：源节点、目标节点、边类型、文件路径、行号。
//
// 内存型后端无需该接口：查询出的是原始边对象指针，原地修改字段即可自动持久化。
// 磁盘型后端返回的是独立数据副本：若仅修改副本属性并调用 SetEdgeProvenance，
// 只会写入来源与层级，其余字段更新会丢失。
// 全链路确认边属性时调用本方法，保证所有后端的数据更新都能落地。
// 未匹配到对应边记录则不执行任何操作。
type EdgePersister interface {
	// 持久化一条边的全量可变属性
	PersistEdgeAttributes(e *basetypes.Edge)
}

// EdgesByKindsScanner 可选接口，后端可按需实现。
// 单次后端往返，流式返回**指定多类边**的全部数据。
// 降级方案：Go 层先拉取全量边再过滤；磁盘后端会加载整张边表（gortex 工作区约28.6万条），
// 而多数链路分析仅需少数几类边，全表扫描资源浪费严重。
//
// 现有单类型查询 EdgesByKind 需多次调用；本接口支持多类型批量查询，
// 后端通过 IN 条件一次性过滤，减少多次请求与解析开销。
// 传入单个边类型时，行为与原单类型接口完全一致，调用方无需额外分支判断。
//
// 规则约束：
// 1. 边类型列表为空，直接返回空结果，禁止全表扫描；
// 2. 支持流式提前终止：消费方终止遍历后，后端必须同步停止数据输出。
//
// 可选能力：未实现时，降级为循环调用单类型边查询接口。
type EdgesByKindsScanner interface {
	// 按多类边类型流式查询边数据
	EdgesByKinds(kinds []basetypes.EdgeKind) iter.Seq[*basetypes.Edge]
}

// NodesByKindsScanner 可选接口，后端可按需实现。
// 单次后端往返，批量查询**指定多类节点**。
// 替代原有逻辑：全量拉取所有节点、再在 Go 层按类型过滤。
// 待办、陈旧代码、归属、覆盖率等元数据分析场景，往往只需要1~2类节点，
// 原方案每次都加载全量节点表（gortex 工作区约7万条），效率低下。
//
// 设计原因：区别于循环调用单类型节点查询
// 单类型接口每调用一次就发起一次查询、重建解析器；多类型合并为一条 IN 条件查询，
// 直接返回合并结果，减少往返次数与解析开销。
// 内部自动去重：输入重复节点类型不会重复查询，行为与内存版保持一致。
//
// 规则约束：节点类型列表为空，直接返回 nil，不访问后端存储。
//
// 可选能力：未实现时，降级为全量节点遍历过滤逻辑。
type NodesByKindsScanner interface {
	// 按多类节点类型批量查询节点数据
	NodesByKinds(kinds []basetypes.NodeKind) []*basetypes.Node
}

// EdgeAdjacencyForKinds 可选接口，后端可按需实现。
// 流式返回满足双重过滤条件的边起止节点ID对：
// 边类型属于指定集合，且边的源、目标节点也均属于指定节点类型集合。
//
// 原有实现：先查询多类边、再在Go层过滤节点类型。
// 磁盘后端会加载每条边的十余项字符串字段，gortex工作区约28.6万条边，
// 但中心性、介数等计算仅需要「源节点ID+目标节点ID」，大量字段属于冗余传输。
// 优化方案：后端内部完成多条件关联过滤，仅投影输出两列ID，
// 跨类型无效边、多余字段均不向外返回。
//
// 约束规则：
// 1. 边类型列表或节点类型列表为空，直接返回空，禁止全表扫描；
// 2. 支持流式提前终止，消费方停止遍历后，后端必须同步停止输出。
//
// 可选能力：未实现时，自动降级为 EdgesByKinds 查询 + 上层过滤逻辑。
type EdgeAdjacencyForKinds interface {
	EdgeAdjacencyForKinds(edgeKinds []basetypes.EdgeKind, nodeKinds []basetypes.NodeKind) iter.Seq[[2]string]
}

// ExternalCallCandidates 外部调用候选边专用下沉接口（可选）。
// ExternalCallCandidateEdges 仅返回两类调用/引用边：
// 1. 目标为未建立索引的外部包终端节点（第三方依赖、标准库、外部组件，含带仓库前缀的标准库节点）；
// 2. 已预生成的 external-call:: 类型节点。
// 以上均是外部调用合成逻辑的目标数据。
//
// 磁盘后端利用通配符匹配+局部索引直接筛选数据，
// 无需全量序列化所有调用边、再到Go层做前缀过滤。
// 即便底层走全表扫描，也能节省大规模图下的对象序列化、内存分配开销。
//
// 可选能力：后端未实现时，降级为按类型查边 + 上层前缀过滤；
// 内存存储本身无序列化开销，降级逻辑对性能影响很小。
type ExternalCallCandidates interface {
	ExternalCallCandidateEdges() []*basetypes.Edge
}

// CommunityCrossingsByKind 可选接口，后端可按需实现。
// 传入边类型集合、节点-社区映射表，按**源节点**统计跨社区边数量。
// 跨社区边定义：边的源节点与目标节点分属不同社区。结果以源节点ID为键、跨边数量为值。
//
// 原有逻辑：热点分析模块两次遍历指定类型边，在Go层统计跨社区数量。
// gortex 工作区需加载约28.6万条完整边数据（每条含十余字段），最终仅得到千条聚合结果，资源浪费极大。
// 优化方案：后端仅返回「源ID、目标ID」极简字段，社区对比逻辑仍放在Go层
// （因社区归属并非节点固有字段，无法在存储层完成）。
//
// 约束规则：
// 1. 边类型列表或节点-社区映射表为空，直接返回 nil；
// 2. 仅保留计数大于0的源节点，零计数记录必须过滤，调用方可直接判断键是否存在。
//
// 可选能力：未实现时，降级为遍历 EdgesByKind 并在上层统计。
type CommunityCrossingsByKind interface {
	CommunityCrossingsByKind(kinds []basetypes.EdgeKind, nodeToComm map[string]string) map[string]int
}

// NodeIDsByKinds 可选接口，后端可按需实现。
// 仅返回指定类型节点的**ID列表**，替代需要完整节点对象的旧逻辑。
// 应用场景：介数、热点等排名计算，仅需遍历节点ID。
// 原方案会通过 cgo 传输整条节点数据（十余字符串字段），本接口做字段投影，
// 大幅减少跨层内存分配，开销下降一个数量级。
//
// 约束规则：
// 1. 节点类型列表为空，直接返回 nil，不访问存储；
// 2. 输入重复节点类型时，后端自动去重，输出不产生重复ID。
//
// 可选能力：未实现时，降级使用 NodesByKinds 再提取ID。
type NodeIDsByKinds interface {
	NodeIDsByKinds(kinds []basetypes.NodeKind) []string
}

// EdgeKindCounter 可选接口，后端可按需实现。
// 存储层完成边类型分组计数，返回「边类型 → 出现总数」映射。
// 用于异常连接分析，快速筛选**稀有边类型**（占比低于阈值的边）。
// 原方案：全量加载28.6万条边再分组统计；优化后仅返回约30条分类计数结果。
//
// 约束规则：图中无边数据时，返回 nil 或空映射，调用方需统一视为“无稀有边”。
//
// 可选能力：未实现时，降级为 AllEdges 全量遍历并分组统计。
type EdgeKindCounter interface {
	EdgeKindCounts() map[basetypes.EdgeKind]int
}

// CrossRepoEdgeRow 是跨仓库边聚合查询返回的单条结果行。
// Kind：跨仓库关系对应的边类型，原始值直接返回
// FromRepo：源节点所属仓库前缀
// ToRepo：目标节点所属仓库前缀
// Count：该组（边类型、源仓库、目标仓库）组合下的边总数量
type CrossRepoEdgeRow struct {
	Kind     basetypes.EdgeKind
	FromRepo string
	ToRepo   string
	Count    int
}

// CrossRepoEdgeAggregator 可选接口，后端可按需实现，用于返回按规则分组后的跨仓库边统计结果。
// 该接口供架构分析模块做跨仓库数据汇总使用。
// 原有实现逻辑：全量遍历所有边，再逐边查询源、目标节点以获取仓库信息，
// gortex 工作区需加载约 28.6 万条边，并产生数千次节点查询，最终仅得到不足 100 条跨仓库汇总数据，资源浪费严重。
// 优化方案：后端内部执行分组聚合，仅返回分组后的统计结果。
//
// 跨仓库边由 graph.BaseKindForCrossRepo 定义固定边类型集合；
// 磁盘后端必须严格使用该类型集合过滤，单仓库场景直接返回空列表，禁止全图扫描。
//
// 可选能力：后端未实现时，架构分析自动降级为全量遍历边+逐节点查询的原有逻辑。
type CrossRepoEdgeAggregator interface {
	CrossRepoEdgeCounts() []CrossRepoEdgeRow
}

// FileImportCountRow 是文件导入聚合查询返回的单条结果行。
// FilePath：被导入的文件路径。若导入边直接指向文件节点，则取目标节点ID作为路径；
// Count：所有指向该文件的独立导入关系边总数。
type FileImportCountRow struct {
	FilePath string // 被导入文件路径/文件节点ID
	Count    int    // 导入次数
}

// FileImportAggregator 可选接口，后端可按需实现。
// 单次后端请求，按目标文件维度统计文件被导入的总次数。
// 该能力供「高频被导入文件」分析使用，仓库概览、查询推荐等功能均会调用。
//
// 原有实现：全量读取所有边，再逐边查询目标节点获取文件路径，最后按路径分组统计。
// gortex 工作区需加载约 28.6 万条边，并伴随大量节点查询，仅为输出导入排行列表。
// 优化方案：后端内部完成分组聚合，仅返回每个文件的导入计数结果。
//
// 范围约束规则：
// 1. 入参 scope 非空时，仅统计目标节点ID在该列表内的导入边（会话/工作区范围限制）；
// 2. scope 为非空空切片，直接返回 nil，禁止全图扫描；
// 3. scope 为 nil，表示不做范围限制，统计全部导入边。
//
// 可选能力：后端未实现时，自动降级为全量遍历边 + 上层分组统计的原有逻辑。
type FileImportAggregator interface {
	FileImportCounts(scope []string) []FileImportCountRow
}

// InDegreeForNodes 可选接口，后端可按需实现。
// 单次查询，批量统计指定节点集合的**总入边数量**（不区分边类型）。
// 区别于全局入边计数器 InEdgeCounter：本接口限定在调用方传入的节点范围内，
// 且统计所有类型入边。
// 异常连接分析场景仅需统计当前会话范围内节点，旧方案加载全量边数据（约28.6万条），
// 资源消耗高。本接口按指定节点范围统计，避免全表扫描。
//
// 约束规则：
// 1. 节点ID列表为空，直接返回 nil，禁止全表扫描；
// 2. 入边数为0的节点可不在结果中返回，调用方取值默认按0处理。
//
// 可选能力：未实现时，降级为全量边遍历并分组统计。
type InDegreeForNodes interface {
	InDegreeForNodes(ids []string) map[string]int
}

// ReachableForwardByKinds 可选接口，后端可按需实现。
// 基于指定起始节点、指定边类型，**正向传递闭包查询**：
// 沿着出边递归查找所有可达节点，单次后端往返返回全部结果。
//
// 原有降级方案：Go 层逐层 BFS 广度优先遍历，逐个节点查询出边。
// 大型代码库下，遍历过程会产生数万次跨层请求，性能极差。
// 主要用于未测试符号分析：以测试文件内函数/方法为起点，
// 沿调用、引用边查找所有被测试覆盖的代码符号。
//
// 约束规则：
//  1. 起始种子节点列表为空，直接返回 nil；
//  2. 边类型列表为空，无路径可遍历，直接返回原始种子节点集合；
//  3. 返回 map：键为所有可达节点ID（包含原始种子），值固定为 true，
//     数据结构与内存版保持一致，上层逻辑无需改动。
//
// 可选能力：未实现时，降级为分层 BFS + 逐节点查出边的原有逻辑。
type ReachableForwardByKinds interface {
	ReachableForwardByKinds(seeds []string, kinds []basetypes.EdgeKind) map[string]bool
}

// ThrowerErrorRow 是异常抛出关系聚合结果行
// ThrowerID：抛出异常的代码节点ID（EdgeThrows 关系的源节点）
// ErrorTargets：该抛出节点通过异常抛出边关联的所有异常类型节点ID集合
// ErrorMsgs：该节点向外抛出的所有文本异常提示信息
// Throws：异常抛出边总条数（同一位置可多次抛出同类型异常）
// FilePath / Line：代码所在文件路径、行号，取自第一条异常边或抛出节点自身，
// 上层无需再额外查询节点信息
type ThrowerErrorRow struct {
	ThrowerID    string
	FilePath     string
	Line         int
	Throws       int
	ErrorTargets []string
	ErrorMsgs    []string
}

// ThrowerErrorSurfacer 可选接口，后端可按需实现
// 用于在存储层完整执行「异常表面分析」聚合统计。
// 原有降级逻辑：先遍历所有异常抛出边做聚合，再逐个查询抛出节点的输出边以获取异常文本；
// 磁盘后端需要两次全边扫描 + 多轮循环查询，开销较高。
// 优化方案：后端内部完成两次分组聚合，直接返回组装好的完整结果。
//
// pathPrefix：按文件路径前缀过滤异常抛出边；空前缀代表不限制范围，全量统计。
// 结果已自动按「抛出节点+异常类型」「抛出节点+异常文本」去重，
// 上层可直接进行排序、截断等后续处理，无需再次分组。
//
// 可选能力：未实现时，自动降级为全量边遍历+多层查询的原有逻辑。
type ThrowerErrorSurfacer interface {
	ThrowerErrorSurface(pathPrefix string) []ThrowerErrorRow
}

// MemberMethodInfo 是按类型聚合的成员方法结果行
// MethodID：方法节点唯一ID
// Name：方法名称，用于接口实现、方法重写的匹配校验
// FilePath / StartLine：方法所在文件路径、起始行号，用于生成方法重写关系边
// RepoPrefix：仓库前缀，供 gRPC 存根调用解析器做同仓库优先级判断，无需额外查节点
type MemberMethodInfo struct {
	MethodID   string
	Name       string
	FilePath   string
	StartLine  int
	RepoPrefix string
}

// MemberMethodsByType 可选接口，后端可按需实现
// 一次性返回聚合结果：以类型节点ID为键，对应下属所有方法信息列表为值。
// 数据来源：所有源节点为方法类型的 EdgeMemberOf（成员归属）关系边。
//
// 原有降级逻辑：先查询所有成员归属边，再逐边查询源节点，筛选出方法节点并读取字段。
// 磁盘后端会产生多轮往返，每次节点查询都会拉取大量冗余字段与元数据，仅为提取4个基础字段。
// 优化方案：后端内部完成关联查询，仅返回解析器所需的目标字段，单次请求拿到完整聚合数据。
//
// 约束规则：
// 1. 无任何数据时直接返回 nil；
// 2. 没有成员方法的类型，不会出现在结果中；
// 3. 同一方法多次归属同一类型会自动合并，保证 MethodID 唯一，不重复返回。
//
// 可选能力：未实现时，回退为遍历边+逐节点查询的原有逻辑。
type MemberMethodsByType interface {
	MemberMethodsByType() map[string][]MemberMethodInfo
}

// StructuralParentEdgeRow 结构层级父关系结果行
// FromID / ToID：子节点ID、父节点ID
// FromKind / ToKind：子、父节点类型，上层无需额外查询节点做类型校验
// Origin：关系边的解析层级标识，用于方法重写推断逻辑中确定重写边的来源属性
type StructuralParentEdgeRow struct {
	FromID   string
	ToID     string
	FromKind basetypes.NodeKind
	ToKind   basetypes.NodeKind
	Origin   string
}

// StructuralParentEdges 可选接口，后端可按需实现
// 一次性查询三类结构关系边：继承、实现、组合，且两端节点必须为**类型/接口**节点。
// 后端直接投影返回节点ID、节点类型、边来源标识，单次请求完成查询。
//
// 原有降级逻辑：先全量读取所有边，再逐边查询源、目标节点做类型过滤。
// 磁盘后端需加载约28.6万条全量边，再叠加海量节点查询，开销极大。
// 优化方案：后端内部完成两节点类型过滤、关联查询，仅返回有效结构关系数据。
//
// 规则约束：
// 1. 无数据时直接返回 nil；
// 2. 自动过滤两端并非类型/接口的无效边，上层无需再次校验。
//
// 可选能力：未实现时，降级为全量边遍历 + 逐节点查询过滤的原有逻辑。
type StructuralParentEdges interface {
	StructuralParentEdges() []StructuralParentEdgeRow
}

// CrossRepoCandidateRow 跨仓库候选边结果行
// Edge：原始基础类型边实例，上层会改写其 CrossRepo 标识，并生成对应的跨仓库类型边
// FromRepo：源节点所属仓库前缀
// ToRepo：目标节点所属仓库前缀
type CrossRepoCandidateRow struct {
	Edge     *basetypes.Edge
	FromRepo string
	ToRepo   string
}

// CrossRepoCandidates 可选接口，后端可按需实现
// 单次查询返回符合条件的边：
// 1. 边类型存在对应的跨仓库映射类型；
// 2. 边两端节点分属**不同非空仓库**。
//
// 原有降级逻辑：全量读取所有边，再逐边查询源、目标节点获取仓库标识，判断是否跨仓库。
// 磁盘后端需传输全量表数据，并产生大量节点查询，效率低下。
// 优化方案：后端按指定边类型、仓库前缀不一致两个条件统一过滤，仅返回有效跨仓库候选边。
//
// 入参 baseKinds：基础边类型集合（系统已定义跨仓库映射的类型），后端必须严格使用该集合做匹配。
// 单仓库环境、节点无仓库前缀时，直接返回空结果。
//
// 可选能力：未实现时，降级为全量边遍历 + 逐节点查询判断的原有逻辑。
type CrossRepoCandidates interface {
	CrossRepoCandidates(baseKinds []basetypes.EdgeKind) []CrossRepoCandidateRow
}

// ExtractCandidateRow 代码提取候选节点统计结果行
// NodeID：节点唯一标识
// Name：节点名称
// FilePath：所属文件路径
// StartLine / EndLine：代码起始行、结束行
// LineCount：代码总行数（结束行 - 起始行 + 1），起止行号为0的记录会被后端过滤
// CallerCount：调用方数量（按源节点+边类型去重统计）
// FanOut：向外调用数量（按目标节点+边类型去重统计）
type ExtractCandidateRow struct {
	NodeID      string
	Name        string
	FilePath    string
	StartLine   int
	EndLine     int
	LineCount   int
	CallerCount int
	FanOut      int
}

// ExtractCandidatesScanner 可选接口，后端可按需实现
// 用于代码提取候选节点排序筛选，由存储层完成两轮聚合关联查询：
// 按端点去重统计入调用数、出调用数，再关联节点基础信息。
//
// 原有降级逻辑：全量读取所有节点，再逐个节点查询入边、出边做统计。
// gortex 工作区约3万节点，每个节点两次边查询，反复加载完整边数据，仅用于去重计数，资源开销极大。
// 优化方案：存储引擎内部完成去重计数、多阈值过滤，仅返回符合条件的最终数据。
//
// 规则说明：
// 1. 边类型列表为空，直接返回空结果；业务固定传入调用、跨仓库调用两类边；
// 2. pathPrefix 按文件路径前缀范围筛选，空前缀代表全目录扫描；
// 3. 后端自动计算代码行数、并按最小行数、最小调用数、最小出调用数三重阈值过滤；
// 4. 输出结果与原Go层遍历逻辑完全一致。
//
// 可选能力：未实现时，降级为全量节点遍历 + 逐节点查边统计的原有逻辑。
type ExtractCandidatesScanner interface {
	ExtractCandidates(
		kinds []basetypes.EdgeKind,
		minLines, minCallers, minFanOut int,
		pathPrefix string,
	) []ExtractCandidateRow
}

// FileSymbolNameRow 文件-符号名称结果行
// FilePath：文件路径，与入参路径保持一致
// Name：文件内的符号名称，仅包含函数、方法、类型、接口四类符号
// 单个文件可对应多条结果
type FileSymbolNameRow struct {
	FilePath string
	Name     string
}

// FileSymbolNamesByPaths 可选接口，后端可按需实现
// 单次请求，批量查询指定文件列表内、指定类型的符号名称；
// 结果自动去重并按规则排序，以（文件路径，符号名）维度返回。
//
// 原有降级逻辑：匹配到关联变更后，逐文件调用 GetFileNodes 查询节点，
// 每条结果都要发起一次文件查询，多文件场景下往返次数多。
// 优化方案：后端通过 IN 条件批量过滤文件与节点类型，单次查询输出所有结果。
//
// 约束规则：
// 1. 文件路径列表为空，直接返回 nil，禁止全表扫描；
// 2. 目标文件内无符合类型的符号，则不在结果中体现；
// 3. 上层按文件路径做索引，缺失路径统一视为“无对应符号”。
//
// 可选能力：未实现时，降级为逐文件查询节点的原有逻辑。
type FileSymbolNamesByPaths interface {
	FileSymbolNamesByPaths(paths []string, kinds []basetypes.NodeKind) []FileSymbolNameRow
}

// ClassHierarchyRow 类层级遍历结果行
// Path：从起始节点出发、按 BFS 顺序记录的途经节点 ID 路径（不含起始节点）
// EdgeKinds：每一跳对应的边类型，与 Path 数组一一对应；
// 单跳路径两个数组长度均为1，深度为 N 的遍历，两个数组长度均为 N
type ClassHierarchyRow struct {
	Path      []string
	EdgeKinds []basetypes.EdgeKind
}

// ClassHierarchyTraverser 可选接口，后端可按需实现
// 在存储层完成以指定节点为根的类继承子图遍历，支持向上、向下双向遍历，单次/两次请求即可完成。
//
// 原有降级逻辑：业务层逐层 BFS 遍历，每一层节点都要单独查询节点、入边/出边。
// 若接口实现者多、遍历深度达5层，会产生数百次跨层请求，仅为获取数十条关系边，开销极高。
//
// 入参说明：
// kinds：遍历允许的边类型（继承、实现、组合、重写四类结构边）
// depth：最大遍历跳数（深度上限）
// direction 遍历方向：
//
//	up：沿节点出边向上遍历
//	down：沿节点入边向下遍历
//
// 约束规则：
// 1. 边类型列表为空、深度≤0、起始节点不存在，直接返回 nil；
// 2. 后端自动按「路径终点+最后一跳边类型」去重，避免重复数据；
// 3. 上层可根据路径与边类型，还原完整遍历节点集合与关系边。
//
// 可选能力：未实现时，降级为业务层原生 BFS 逐层查询逻辑。
type ClassHierarchyTraverser interface {
	ClassHierarchyTraverse(
		seedID string,
		direction string,
		kinds []basetypes.EdgeKind,
		depth int,
	) []ClassHierarchyRow
}

// FileEditingContextResult 文件编辑上下文查询结果结构体
// FileNode：当前文件自身节点
// Defines：该文件内定义的所有代码节点（签名信息从元数据中获取）
// Imports：文件的所有导入依赖边
// CalledBy：文件内符号的**外部一级调用方**（过滤掉文件内部调用）
// Calls：文件内符号的**外部一级被调用方**（过滤掉文件内部调用）
type FileEditingContextResult struct {
	FileNode *basetypes.Node
	Defines  []*basetypes.Node
	Imports  []*basetypes.Edge
	CalledBy []*basetypes.Node
	Calls    []*basetypes.Node
}

// FileEditingContext 可选扩展接口
// 一次性获取单个文件完整编辑上下文：文件节点、内部定义符号、导入关系、
// 外部一级调用方、外部一级被调用方。
// 原有降级逻辑：遍历文件内所有符号，逐个查询调用方、调用链路；
// 一个包含30个函数的文件会触发60次独立查询，磁盘后端往返开销极高。
//
// 入参 kinds：限定作为调用目标的节点类型（函数、方法）。
// 整套数据分多段固定请求完成，全部在存储层聚合后返回。
//
// 可选能力：未实现时，降级为逐符号循环查询调用关系的原有逻辑。
type FileEditingContext interface {
	FileEditingContext(filePath string, kinds []basetypes.NodeKind) *FileEditingContextResult
}

// FileSubGraphReader 文件子图读取接口（可选）
// 单次请求返回**文件完整邻接子图**：文件节点、文件内所有从属节点、所有关联边。
//
// 降级逻辑说明：
// 内存后端单节点查边本身开销低，直接使用原有逻辑；
// 磁盘后端若逐节点查询入边/出边，符号越多请求越多，一份含547个符号的文件会产生近5000次往返，
// 再额外做去重处理，效率极差。
// 优化方案：后端基于节点、边索引执行单次查询，一次性返回全量子图。
//
// 返回规则：
// 1. 结果已自动去重；
// 2. 文件不存在：返回 (nil, nil)；
// 3. 空文件（仅文件节点、无代码符号）：返回 ([文件节点], nil)；
// 上层可自行过滤文件节点、导入节点，得到纯业务符号。
//
// 可选能力：未实现时，降级为按文件查节点 + 逐节点查入/出边的原有逻辑。
type FileSubGraphReader interface {
	GetFileSubGraph(filePath string) (nodes []*basetypes.Node, edges []*basetypes.Edge)
}

// FrontierHop 图遍历单跳结果单元
// Edge：与源节点相连的关系边
// Neighbor：边另一端的邻接节点（已填充基础字段，元数据置空，遍历逻辑无需使用）
// 作用：BFS 遍历时，一次性拿到边+邻接节点，避免每条边再单独查节点
type FrontierHop struct {
	Edge     *basetypes.Edge
	Neighbor *basetypes.Node
}

// FrontierExpander 遍历边界扩展接口（可选后端能力）
// 传入一批源节点ID，单次请求返回所有指定类型的邻接边 + 对应邻接节点，
// 专门为广度优先遍历（BFS）提供批量边界扩展能力。
//
// forward 遍历方向：
// true  沿**出边**遍历（邻接节点为边目标节点）
// false 沿**入边**遍历（邻接节点为边源节点）
// kinds：目标边类型集合，不允许为空
// limit：单次结果行数上限，限制高扇出节点返回数据量，防止查询过载
//
// 降级逻辑：
// 磁盘后端优先使用本接口批量查询；未实现则退化为逐节点查入/出边 + 单独查节点。
// 内存后端本身读取开销极低，无需批量优化。
type FrontierExpander interface {
	ExpandFrontier(ids []string, forward bool, kinds []basetypes.EdgeKind, limit int) []FrontierHop
}

// FileSubGraphCountReader 文件子图计数接口（可选后端能力）
// 是 FileSubGraphReader 的纯计数版本：只返回文件内所有节点、以及节点关联的**独立边总数**，
// 不返回完整边对象，大幅减少数据传输。
//
// 业务背景：
// 文件概览、精简报表、gcx 格式输出仅需要节点数、总边数这类统计值，
// 原有方案会传输数千条完整边数据，开销极大。
// JSON 全量输出、按置信度分类汇总等场景仍使用完整子图接口。
//
// 降级逻辑：
// 未实现时，先拉取完整文件子图，再通过边集合长度计算总数；
// 内存后端查询本身高效，仅磁盘后端优化收益显著。
type FileSubGraphCountReader interface {
	GetFileSubGraphCounts(filePath string) (nodes []*basetypes.Node, edgeCount int)
}

// NodeDegreeByKinds 按节点类型统计度数接口（可选后端能力）
// 后端统一计算指定类型节点的总入边、出边数量，专门服务于代码知识盲区分析场景。
//
// 原有降级方案：先查出所有目标节点，再把约3万节点ID拼成列表传入度数查询，
// 后端需要逐行比对节点列表，匹配开销高。
// 优化方案：直接基于节点类型做索引筛选，按节点分组统计，分方向完成查询，充分利用索引提升效率。
//
// pathPrefix：按文件路径前缀限定范围，空前缀代表全局扫描。
// 节点类型列表为空时直接返回 nil，禁止全图扫描。
//
// 返回结构与 NodeDegreeRow 保持一致，但 UsageInCount 固定为 0；
// 知识盲区分析仅需总度数，无需细分使用类子集统计，避免多余逻辑耦合。
//
// 可选能力：未实现时，降级为「先查节点集合 + 节点ID列表批量查度数」的原有逻辑。
type NodeDegreeByKinds interface {
	NodeDegreeByKinds(kinds []basetypes.NodeKind, pathPrefix string) []NodeDegreeRow
}
