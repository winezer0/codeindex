package tstypes

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	"github.com/winezer0/codeindex/semantic/tstypes/langspec"
)

// maxFileBytes 用于在语义增强阶段拦截异常超大生成源码文件；
// 超过该阈值的文件会直接跳过，设计思路与索引器自身的文件大小拦截逻辑保持一致。
const maxFileBytes = 4 << 20

// astConfidence 标记本引擎新增/确认关联边的置信度。
// 该值刻意低于编译器级ConfirmEdge使用的1.0：基于tree-sitter的作用域分析仅依靠语法结构推导，未经过完整类型校验。
const astConfidence = 0.95

// extendsWalkDepth 限制向上遍历继承类链（EdgeExtends关联链路）查找父类方法的最大递归深度。
const extendsWalkDepth = 3

// fileRef 待分析的图文件节点，绑定其本地磁盘物理路径
type fileRef struct {
	node    *basetypes.Node
	absPath string
}

// languageFiles 根据语言配置筛选符合条件的图文件节点：
// 仅匹配指定仓库前缀repoPrefix、归属repoRoot本地仓库目录、且语言在spec语言列表内的文件，同时文件必须真实存在于磁盘。
func languageFiles(g graph_store.Store, spec *langspec.LangSpec, repoPrefix, repoRoot string) []fileRef {
	langs := make(map[string]bool, len(spec.Languages))
	for _, l := range spec.Languages {
		langs[l] = true
	}
	var out []fileRef
	for n := range g.NodesByKind(basetypes.KindFile) {
		if !langs[n.Language] || n.RepoPrefix != repoPrefix {
			continue
		}
		ref, ok := fileRefFor(n, repoRoot)
		if !ok {
			continue
		}
		out = append(out, ref)
	}
	return out
}

// fileRefFor 将图中的文件节点映射为repoRoot下的本地绝对路径：
// 自动剔除节点路径中携带的仓库前缀RepoPrefix，同时校验文件是否存在、是否为普通文件、大小是否未超限。
func fileRefFor(n *basetypes.Node, repoRoot string) (fileRef, bool) {
	rel := n.FilePath
	if n.RepoPrefix != "" {
		rel = strings.TrimPrefix(rel, n.RepoPrefix+"/")
	}
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	if fi, err := os.Stat(abs); err != nil || fi.IsDir() || fi.Size() > maxFileBytes {
		return fileRef{}, false
	}
	return fileRef{node: n, absPath: abs}, true
}

// analyzeFile 解析单个文件并执行绑定器遍历逻辑。
// 函数逻辑不修改图存储，无状态副作用，可安全并发多协程执行。
func analyzeFile(spec *langspec.LangSpec, ref fileRef) (*fileFacts, error) {
	src, err := os.ReadFile(ref.absPath)
	if err != nil {
		return nil, err
	}
	grammar := spec.GrammarFor(ref.node.FilePath)
	if grammar == nil {
		return nil, nil
	}
	tree, err := prequery.ParseFile(src, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	facts := &fileFacts{file: ref.node.FilePath, repoPrefix: ref.node.RepoPrefix}
	newBinder(spec, src, facts).run(tree.RootNode())
	return facts, nil
}
