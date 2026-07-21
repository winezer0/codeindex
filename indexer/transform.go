package indexer

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"
)

// defaultTransformTimeout 限制变换子进程的默认超时时间。
const defaultTransformTimeout = 30 * time.Second

// contentTransform 在解析前重写文件的原始字节（偏移量可能发生变化）。
type contentTransform interface {
	name() string
	matches(path string) bool
	apply(path string, src []byte) ([]byte, error)
	// asLanguage 返回此变换将匹配文件重新归类为的语言，""表示不重新归类。
	asLanguage() string
}

// preParseTransform 在解析前重写文件字节，但不改变任何字节的偏移量——
// 其输出与输入的长度完全相同，因此每个符号的行/列位置相对于原始文件保持不变。
// 它在偏移量变化的 contentTransforms（BOM 剥离、命令重写）之前运行，
// 所以 preParseTransform 始终看到原始布局。
type preParseTransform interface {
	name() string
	matches(path string) bool
	// rewrite 返回变换后的字节。它必须返回与 src 相同长度的切片；
	// pipeline 会丢弃（并记录日志）改变长度的结果，以确保偏移保留保证不会被悄悄破坏。
	rewrite(path string, src []byte) []byte
}

// transformPipeline 在解析器看到文件之前，按顺序对其字节应用一组内容变换。
// 偏移保留的 prePass 先运行，然后是偏移变化的变换。
type transformPipeline struct {
	prePass    []preParseTransform
	transforms []contentTransform
	logger     *zap.Logger
}

// newTransformPipeline 构建管道：
// 始终启用的 BOM 剥离器，然后是每条用户声明的外部命令变换（按配置顺序）。
func newTransformPipeline(rules []TransformRule, logger *zap.Logger) *transformPipeline {
	if logger == nil {
		logger = zap.NewNop()
	}
	p := &transformPipeline{logger: logger}
	// 偏移保留的预解析槽：将对解析器有害的区域空白化，而不移位位置。
	p.prePass = append(p.prePass, csharpPreprocBlankTransform{})
	p.transforms = append(p.transforms, bomStripTransform{})
	for _, r := range rules {
		if len(r.Command) == 0 {
			logger.Warn("indexer: transform rule has no command; ignored",
				zap.String("name", r.Name))
			continue
		}
		p.transforms = append(p.transforms, newCommandTransform(r))
	}
	return p
}

// addPrePass 注册一个偏移保留的预解析变换。
func (p *transformPipeline) addPrePass(t preParseTransform) {
	p.prePass = append(p.prePass, t)
}

// run 按顺序将每个匹配的变换应用于 src。
// 出错的变换会被记录日志并跳过——保留前一阶段的字节，因此一个失败的处理器不会丢弃文件。
func (p *transformPipeline) run(path string, src []byte) []byte {
	if p == nil {
		return src
	}
	out := src
	// 偏移保留的预解析槽先执行：在不移动任何字节的情况下中和对解析器有害的区域，
	// 因此下面的偏移变化变换仍然看到原始布局，位置保持精确。
	for _, t := range p.prePass {
		if !t.matches(path) {
			continue
		}
		res := t.rewrite(path, out)
		if len(res) != len(out) {
			p.logger.Warn("indexer: pre-parse transform changed length; dropped to preserve offsets",
				zap.String("transform", t.name()), zap.String("file", path),
				zap.Int("want_len", len(out)), zap.Int("got_len", len(res)))
			continue
		}
		out = res
	}
	for _, t := range p.transforms {
		if !t.matches(path) {
			continue
		}
		res, err := t.apply(path, out)
		if err != nil {
			p.logger.Warn("indexer: content transform failed; keeping untransformed bytes",
				zap.String("transform", t.name()), zap.String("file", path), zap.Error(err))
			continue
		}
		out = res
	}
	return out
}

// languageFor 返回某个变换将 path 重新归类为的语言，或 "" 表示没有变换匹配。
// 允许扩展名不被原生索引的文件（例如 .pdf）仍然到达提取器。
func (p *transformPipeline) languageFor(path string) string {
	if p == nil {
		return ""
	}
	for _, t := range p.transforms {
		if t.asLanguage() != "" && t.matches(path) {
			return t.asLanguage()
		}
	}
	return ""
}

// sniffPrefixBytes 限制在注册表无法识别扩展名的文件上进行 shebang 探测时读取的前缀大小。
const sniffPrefixBytes = 512

// readSniffPrefix 从 path 读取最多 sniffPrefixBytes 字节进行内容探测。
// 任何错误时返回 nil——调用者将 nil 前缀视为"没有可用内容"，降级为基于名称的检测。
func readSniffPrefix(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, sniffPrefixBytes)
	n, _ := f.Read(buf)
	if n <= 0 {
		return nil
	}
	return buf[:n]
}

// effectiveLanguage 检测文件的语言：
// 首先使用原生扩展名映射（当 src 存在时，用内容探测消除歧义扩展名，如 .h、.m）；
// 然后对未知扩展名的脚本进行 `#!` shebang 回退（当调用者没有内容时读取有界前缀）；
// 最后是任何将其重新归类的变换规则。
//
// src 可以为 nil——在遍历时和陈旧性检查时没有读取文件的调用者传 nil，
// 仍然通过有界前缀读取获得 shebang 回退。
func (idx *Indexer) effectiveLanguage(path string, src []byte) (string, bool) {
	if lang, ok := idx.registry.DetectLanguageContent(path, src); ok {
		return lang, true
	}
	if lang, ok := contractSourceLanguage(path); ok {
		return lang, true
	}
	if len(src) == 0 {
		if prefix := readSniffPrefix(path); prefix != nil {
			if lang, ok := idx.registry.DetectLanguageContent(path, prefix); ok {
				return lang, true
			}
		}
	}
	if lang := idx.transforms.languageFor(path); lang != "" {
		return lang, true
	}
	return "", false
}

// --- 内置变换：BOM 剥离 -------------------------------------------------

// bomStripTransform 删除前导的 UTF-8 / UTF-16 字节序标记。
// BOM 在偏移量 0 处对 tree-sitter 语法来说不是空白，会破坏第一个 token
// （例如 Go 文件的 `package` 子句），所以剥离它始终是正确的——此变换对每个文件都开启。
type bomStripTransform struct{}

func (bomStripTransform) name() string        { return "bom-strip" }
func (bomStripTransform) matches(string) bool { return true }
func (bomStripTransform) asLanguage() string  { return "" }
func (bomStripTransform) apply(_ string, src []byte) ([]byte, error) {
	return stripBOM(src), nil
}

// stripBOM 丢弃前导的 UTF-8、UTF-16LE 或 UTF-16BE 字节序标记。
func stripBOM(src []byte) []byte {
	switch {
	case len(src) >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF:
		return src[3:]
	case len(src) >= 2 && src[0] == 0xFF && src[1] == 0xFE:
		return src[2:]
	case len(src) >= 2 && src[0] == 0xFE && src[1] == 0xFF:
		return src[2:]
	default:
		return src
	}
}

// --- 用户可插拔：外部命令 --------------------------------------------------

// commandTransform 通过外部程序管道处理文件内容：内容从 stdin 输入，变换后的内容从 stdout 输出。
type commandTransform struct {
	rname   string
	glob    string
	argv    []string
	asLang  string
	timeout time.Duration
}

func newCommandTransform(r TransformRule) *commandTransform {
	timeout := defaultTransformTimeout
	if r.TimeoutSeconds > 0 {
		timeout = time.Duration(r.TimeoutSeconds) * time.Second
	}
	name := r.Name
	if name == "" {
		name = r.Command[0]
	}
	return &commandTransform{
		rname:   name,
		glob:    r.Glob,
		argv:    append([]string(nil), r.Command...),
		asLang:  r.Language,
		timeout: timeout,
	}
}

func (c *commandTransform) name() string       { return c.rname }
func (c *commandTransform) asLanguage() string { return c.asLang }

func (c *commandTransform) matches(path string) bool {
	if c.glob == "" {
		return true
	}
	matched, err := filepath.Match(c.glob, filepath.ToSlash(path))
	if err != nil {
		// 无效的 glob 模式：降级为后缀匹配
		return strings.HasSuffix(filepath.ToSlash(path), strings.TrimPrefix(c.glob, "*"))
	}
	return matched
}

func (c *commandTransform) apply(_ string, src []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	// argv 是操作员声明的配置，不是用户派生的输入。
	cmd := exec.CommandContext(ctx, c.argv[0], c.argv[1:]...) //nolint:gosec
	cmd.Stdin = bytes.NewReader(src)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if stderr := strings.TrimSpace(errBuf.String()); stderr != "" {
			return nil, fmt.Errorf("%w: %s", err, stderr)
		}
		return nil, err
	}
	return out.Bytes(), nil
}

// --- 内置预解析：C# 条件编译指令空白化 ------------------------------------

// csharpPreprocRe 匹配 C# 条件编译指令行——`#if` / `#elif` / `#else` / `#endif`，
// 它是行上的第一个非空白 token（C# 要求，所以锚定在行首）到行尾。
// 结构性指令 `#region` / `#pragma` / `#nullable` / `#define` 可以正常解析，故意保留不动。
var csharpPreprocRe = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:if|elif|else|endif)\b[^\n]*`)

// csharpPreprocBlankTransform 在解析前将 C# 条件编译指令行空白化。
// tree-sitter C# 语法对某些预处理器形式解析不正确；将指令行空白化（同时保留 #if/#else 两个分支上的保护代码，
// 这对于索引所有符号而不考虑构建标志的代码图来说是正确的默认值）可以绕过此问题。
// 替换是逐字符替换为空格，保留制表符和换行符，因此文件长度和每个符号的行/列保持精确：
// 这是一个偏移保留的预解析变换。
type csharpPreprocBlankTransform struct{}

func (csharpPreprocBlankTransform) name() string { return "csharp-preproc-blank" }

func (csharpPreprocBlankTransform) matches(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".cs")
}

func (csharpPreprocBlankTransform) rewrite(_ string, src []byte) []byte {
	return blankCSharpPreprocDirectives(src)
}

// blankCSharpPreprocDirectives 将每个条件编译指令行的字符替换为空格（保留制表符和换行符），
// 保持字节长度相同。当 src 中不含 `#` 时，直接返回 src。
func blankCSharpPreprocDirectives(src []byte) []byte {
	if !bytes.ContainsRune(src, '#') {
		return src
	}
	return csharpPreprocRe.ReplaceAllFunc(src, func(m []byte) []byte {
		out := make([]byte, len(m))
		for i, b := range m {
			if b == '\t' {
				out[i] = '\t' // 保留制表列
			} else {
				out[i] = ' '
			}
		}
		return out
	})
}
