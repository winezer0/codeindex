package modules

import "github.com/winezer0/codeindex/precontext/packageindex"

// PackageMapping 表示单个包名到目录的映射。
type PackageMapping = packageindex.PackageMapping

// PackageIndex 建立逻辑包名到物理目录路径的映射。
type PackageIndex = packageindex.PackageIndex

// NewPackageIndex 创建空的包名索引。
func NewPackageIndex() *PackageIndex {
	return packageindex.NewPackageIndex()
}
