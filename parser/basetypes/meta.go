package basetypes

// MetaSemanticSource 边元数据键名，标记该关联边由语义分析引擎解析生成
const MetaSemanticSource = "semantic_source"

// MetaRefContext 关联边元数据键名，用于手动标记符号引用上下文
// 语言解析器可通过该键提前标注特殊引用场景（如泛型参数），优先级高于自动推导
const MetaRefContext = "ref_context"

// MetaReturnUsage 关联边元数据键名，用于存储函数调用返回值使用场景标识
// 全局唯一标准键，解析器写入标记、查询功能读取展示均统一使用该名称
const MetaReturnUsage = "return_usage"

// MetaSpeculative 内部元数据键，用于标记**推测型关联边**
// 作为全局统一标识：接口默认过滤此类低可信度边，调用方需主动开启才可查询展示
const MetaSpeculative = "speculative"

// MetaVisibility 存在可见性标识visibility
const MetaVisibility = "visibility"
const MetaDoc = "doc"

// MetaIsTest 测试相关分类标识，由索引器的测试关联解析流程生成。
const MetaIsTest = "is_test"
const MetaTestRole = "test_role"
const MetaTestRunner = "test_runner"
const MetaIsTestFile = "is_test_file"
const MetaSectionText = "section_text"

// MetaMode 关系边元数据：标识异步执行模式
const MetaMode = "mode"

// MetaFieldType 字段节点元数据：存储字段原始声明类型字符串
const MetaFieldType = "field_type"

// MetaScopeParent 直接父类类型 TODO 新增替换字符串调用
const MetaScopeParent = "scope_parent"
