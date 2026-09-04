# cfg

## 作用

`cfg` 按需从单个函数或方法源码构建控制流图（CFG），并在 CFG 上执行到达定义分析。它为数据流、污点分析和代码审查提供函数内的执行路径与变量
def-use 关系。

当前支持 Go、Python、JavaScript、TypeScript、Java、Rust 和 Ruby。语法解析复用 parser 包的 tree-sitter
绑定；本包不构建全局调用图，也不在索引阶段自动运行。

## 工作原理

构建过程分为四步：

1. 根据语言选择语法和控制结构规则，解析源码并定位函数根节点；
2. 将连续执行的语句聚合为基本块；
3. 为顺序、条件、循环、`break`、`continue`、`return`、`switch`、异常和 `finally` 建立带标签的边；
4. 从每条语句提取 `Defs`/`Uses`，然后使用位图实现经典 GEN/KILL 到达定义不动点分析。

`ReachingDefinitions` 先计算块级 `IN`/`OUT`，再按语句粒度回放，将变量读取关联到所有可能到达的定义。闭包和嵌套函数按不透明边界处理，不把内部赋值错误归因到外层函数。

## 基本用法

```go
src := []byte(`package demo

func F(x int) int {
	y := x
	if y > 0 {
		y = y + 1
	}
	return y
}`)

graph, err := cfg.Build(src, "go", cfg.Options{})
if err != nil {
	return err
}

reaching := graph.ReachingDefinitions()
for _, chain := range reaching.ChainsFor(2) {
	fmt.Printf("%s at statement %d reaches %v\n", chain.Var, chain.Stmt, chain.Defs)
}
diagram := graph.Mermaid()
```

当传入的是从完整文件截取的函数片段时，用 `LineOffset` 将片段行号映射回文件行号；`FuncName` 可覆盖从 AST 推导出的函数名：

```go
graph, err := cfg.Build(src, "python", cfg.Options{
	LineOffset: 40,
	FuncName:   "module.Handler",
})
```

使用 `SupportedLanguage(language)` 预先检查语言是否可用。`StatementAt(line, definedVar)` 可按文件行和定义变量定位语句。

## 核心类型

- `CFG`：函数名、语言、入口/出口块、基本块、边和扁平语句列表；
- `Block`：连续执行的语句序列；
- `Statement`：行区间、原文、语句种类以及 `Defs`/`Uses`；
- `Edge`：块之间的控制流跳转；
- `ReachingResult`：定义表、块级 `In`/`Out` 和 `UseChain`；
- `EdgeLabel`：`seq`、`true`、`false`、`loop_back`、`break`、`continue`、`return`、`case`、`exception`、`finally`。

## 注意事项

- `Build` 期望源码中包含一个函数/方法定义；没有函数或语言不支持时返回错误。
- 到达定义是过程内、流不敏感分析；它表达“可能到达”，不等同于运行时必然路径。
- Java、JS/TS 类方法可能通过临时 class 包装解析，行号应结合 `LineOffset` 和测试验证。
