// Package pathkey 对文件系统路径做统一Unicode标准化，保证全系统内路径哈希、对比、去重使用完全一致的字节序列，消除不同来源路径编码不一致问题
// 待解决核心问题：各平台文件名Unicode归一化规则不同，同一文件会产出两种字节流：
// 1. macOS APFS/HFS+：文件名自动转为NFD分解形式（例如 é = e + 重音组合字符），目录遍历、FSEvents监听返回NFD字节
// 2. Linux 文件系统：原样保留写入字符，Git/本地编辑器创建文件默认是NFC合成字符
// 3. Git 本身不做归一化：git diff输出提交时原始NFC路径，即便运行在macOS环境
// 后果：同一文件出现两套不同字节标识；图谱按一种编码存节点，用另一编码查询会完全匹配不到，出现符号丢失、监听事件漏处理、快照缓存失效触发全量重索引
// 统一方案：所有路径做键/索引的边界统一转换为NFC标准合成格式；选择NFC作为基准的原因：Git存储格式、行业互通推荐标准、Linux原生默认格式，Linux环境无额外转换开销，仅修复macOS分解字符问题
package pathkey

import "golang.org/x/text/unicode/norm"

// Normalize 将路径字符串规范化为 Unicode NFC 标准形式
// 绝大多数场景下路径仅含 ASCII 字符，会直接原串返回，不调用规范化逻辑，索引高频路径无性能损耗
// 若字符串本身已经是 NFC 格式，norm.NFC.String 也会直接返回原字符串，无内存分配
//
// 该函数仅处理 Unicode 字符组合规范化，不会清洗路径、解析软链接、修改路径分隔符格式
// 如果同时需要 filepath.Clean 或者统一分隔符为斜杠的逻辑，调用方需要单独处理
// 刻意拆分两类逻辑，保证字符规范化与路径格式化职责解耦
func Normalize(p string) string {
	if isASCII(p) {
		return p
	}
	return norm.NFC.String(p)
}

// Equal 判断两条路径是否指向同一个文件位置，会先统一转为 NFC 再对比
// 当路径来源跨操作系统、来自 Git 记录而非本地文件遍历结果时，必须使用该方法替代原生 == 判等
func Equal(a, b string) bool {
	if a == b {
		return true
	}
	return Normalize(a) == Normalize(b)
}

// isASCII 判断字符串是否全部由 ASCII 字符组成（所有字节小于 0x80）
// ASCII 文本在所有 Unicode 标准化形式下表现完全一致，可以直接跳过规范化流程
// 实现采用紧凑字节循环而非按 rune 遍历，避免高频路径下的 UTF-8 解码开销，适合内联优化
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
