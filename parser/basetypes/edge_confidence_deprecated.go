package basetypes

// ConfidenceLabelFor 根据关联边类型与置信分值，返回旧版三类可信度标签 TODO 移除
// 该函数仅用于历史代码兼容；新业务请优先使用 Origin 解析等级体系（OriginRank / MeetsMinTier）
// 新体系可精细区分 LSP、AST 不同精度来源
func ConfidenceLabelFor(kind EdgeKind, confidence float64) string {
	// 第一类：纯结构化AST关联边，由解析器直接提取，统一标记为 原生提取
	switch kind {
	case EdgeDefines, EdgeImports, EdgeContains, EdgeExtends, EdgeMemberOf, EdgeImplements,
		EdgeProvides, EdgeConsumes, EdgeMatches, EdgeBridges,
		EdgeParamOf, EdgeAliases, EdgeComposes, EdgeOverrides, EdgeLicensedAs,
		EdgeOwns, EdgeAuthored, EdgeGeneratedBy, EdgeDependsOnModule,
		EdgePackageWorkspaceMember,
		EdgeCaptures,
		// 框架层关联边：路由、消息队列、ORM、组件渲染等，属于明确结构化关系
		EdgeHandlesRoute, EdgeProducesTopic, EdgeConsumesTopic,
		EdgeModelsTable, EdgeRendersChild,
		EdgeValueFlow, EdgeArgOf, EdgeReturnsTo,
		// 基础设施图谱边：K8s、Kustomize、Docker 等配置资源关系
		EdgeConfigures, EdgeMounts, EdgeExposes, EdgeDependsOn, EdgeUsesEnv,
		// 由结构化关系衍生的能力边
		EdgeReadsEnv, EdgeAccessesField,
		// 跨仓库类型层级关系：实现、继承，与普通结构化边规则一致
		// 跨仓库调用边走下方置信度判定逻辑
		EdgeCrossRepoImplements, EdgeCrossRepoExtends:
		return ConfLabelExtracted
	}

	// 第二类：解析推导类关联边，根据置信分值划分标签
	switch {
	case confidence >= 0.9:
		// 高置信度，归类为原生提取
		return ConfLabelExtracted
	case confidence >= 0.5:
		// 中等置信度，归类为算法推断
		return ConfLabelInferred
	case confidence > 0:
		// 低置信度，归类为存在歧义
		return ConfLabelAmbiguous
	default:
		// 置信度为 0，无类型信息兜底，归类为算法推断
		return ConfLabelInferred
	}
}
