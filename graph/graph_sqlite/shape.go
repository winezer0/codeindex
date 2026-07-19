package graph_sqlite

// Shape 捕获契约请求/响应体对应类型对外暴露的完整结构，挂载在类型图节点的 Meta[basetypes.MetaShape] 字段
// 下游工具（前端Schema面板、contracts校验命令、变更影响分析）可直接基于该结构体对比字段差异，无需重复解析源码
//
// 主动序列化存储结构而非运行时重读源码的原因：跨仓库契约对比场景下，可能仅单侧仓库完成索引，仍需支持字段级差异对比
type Shape struct {
	// Kind 类型定义语法分类标识：
	// "struct"(Go)、"interface"/"type"(TS)、"class"(Python/Java/Kotlin)、"message"(Protobuf)
	Kind   string       `json:"kind"`
	Fields []ShapeField `json:"fields"`
	// Notes 提取器诊断提示，不属于致命错误，用于标注当前结构信息不完整的原因
	Notes []string `json:"notes,omitempty"`
}

// ShapeField 单一结构体/消息内字段的完整描述信息
type ShapeField struct {
	// Name 源码中声明的原始字段名，并非网络传输序列化名称；
	// Go不会将字段小写，序列化别名统一存至JSONTag字段，由消费端自行决定展示名称
	Name string `json:"name"`
	// Type 文本形式类型表达式，支持基础类型、泛型、嵌套自定义类型；
	// 例："string"、"int64"、"[]User"、"Optional[int]"、"List<User>"，后续可升级为符号ID引用
	Type string `json:"type"`
	// JSONTag 序列化传输别名，对应各语言注解：
	// Go结构体json标签、Java Jackson @JsonProperty、Python Pydantic alias、Protobuf json_name；无别名则为空
	JSONTag string `json:"json_tag,omitempty"`
	// Required 标记网络传输时该字段是否必填，各语言判定规则：
	// Go：无omitempty标签 且 字段非指针；
	// TS：字段不带?、不与null/undefined联合；
	// Python：无默认值、类型非Optional/| None；
	// Java：无@Nullable、非Optional<T>；
	// Proto3：默认可选，通过该字段模拟required语义
	Required bool `json:"required"`
	// Repeated 标记是否为数组/切片/列表重复类型
	Repeated bool `json:"repeated,omitempty"`
	// Comment 字段相邻单行文档注释，超长注释会截断，控制图存储数据体积
	Comment string `json:"comment,omitempty"`
}
