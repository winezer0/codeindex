package indexer3

import (
	"go.uber.org/zap"

	"github.com/winezer0/codeindex/resolver3"
	"github.com/winezer0/codeindex/resolver3/crossrepo"
	"github.com/winezer0/codeindex/resolver3/imports"
	"github.com/winezer0/codeindex/resolver3/passes"
)

// Phase2ResolveEdges resolves UNRS placeholder edges to concrete graph nodes.
// Runs after all files are parsed. Includes imports, dataflow materialization,
// type inference, bare-name binding, and cross-repo resolution.
func (idx *Indexer3) Phase2ResolveEdges() {
	// 解析边：UNRS::* 占位符 → 具体 graph 节点 + 导入解析。
	if idx.resolver == nil {
		idx.resolver = resolver3.New(idx.graph)
	}

	// LSP 辅助器：注入编译器级符号解析（TS/JS 等）。
	if idx.config.EnableLSP && idx.semanticMgr != nil {
		if lspHelper := idx.semanticMgr.BuildLSPHelper(idx.rootPath, idx.repoPrefix); lspHelper != nil {
			idx.resolver.SetLSPHelper(lspHelper)
		}
	}

	// 全图解析：UNRS 边 → resolved，导入。
	idx.resolver.ResolveAll()

	// 数据流物化：EdgeArgOf/EdgeReturnsTo 目标 → KindParam 节点。
	idx.materializeDataflowParams()

	// 接口/重写推断：从方法集推断 implements / overrides 边。
	idx.resolver.InferImplements()
	idx.resolver.InferOverrides()

	// 裸名绑定：将 UNRS::<bareName> 边重写到作用域内匹配的局部变量/参数。
	idx.resolver.BindBareNames()

	// 接收者重解析：修复 Go 方法接收者类型边的虚设目标。
	idx.resolver.RebindReceivers()

	// 外部调用合成：为未索引的外部包调用物化占位节点。
	idx.resolver.SynthesizeExternalCalls()

	// 语言内置符号解析：Python eval/exec、PHP system、JS eval 等。
	passes.ResolveLanguageBuiltins(idx.resolver.Graph())

	// TS 别名解析：TypeScript 路径别名（@/* → 实际路径）。
	idx.resolveTypeScriptAliases()

	// 跨仓库解析：同 workspace 内跨 repo 符号引用。
	if idx.resolver != nil && idx.resolver.Graph() != nil {
		cr := crossrepo.NewCrossRepoResolver(idx.resolver.Graph())
		if idx.workspaceFn != nil {
			cr.SetWorkspaceMembership(idx.workspaceFn)
		}
		cr.ResolveAll()
	}

	// 包名索引：注入全局索引供项目内部 import 解析使用。
	if idx.packageIndex != nil {
		imports.SetPackageIndex(idx.packageIndex)
	}

	// 导入路径解析：relative / npm / workspace / go module。
	imports.ResolveRelativeImports(idx.resolver.Graph())
	imports.ResolveNPMImports(idx.resolver.Graph())
	imports.ResolveWorkspaceImports(idx.resolver.Graph())
	imports.ResolveGoModuleImports(idx.resolver.Graph())
	imports.ResolveProjectInternalImports(idx.resolver.Graph())

	// 推测性分发：为动态分发模式（obj["foo"]()、getattr 等）创建低置信度边。
	idx.resolver.ResolveSpeculativeDispatch()

	// 跨包守卫：回退不可达的弱置信度跨包调用边。
	passes.GuardCrossPackageCalls(idx.resolver.Graph())

	// 语义增强：LSP 驱动类型解析。
	if idx.semanticMgr != nil {
		if !idx.config.EnableLSP {
			idx.semanticMgr.DisableLSP()
		}
		roots := map[string]string{idx.config.RepoPrefix: idx.rootPath}
		if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
			idx.logger.Warn("semantic enrichment failed", zap.Error(err))
		} else if len(results) > 0 {
			idx.logger.Info("semantic enrichment completed",
				zap.Int("providers", len(results)))
		}
	}
}
