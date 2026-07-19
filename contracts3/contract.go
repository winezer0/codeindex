// Package contracts3 provides compatibility aliases for the contract model.
package contracts3

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/memstore"
)

// ContractType 表示契约协议或资源类型。
type ContractType = model.ContractType

const (
	ContractHTTP       = model.ContractHTTP
	ContractGRPC       = model.ContractGRPC
	ContractThrift     = model.ContractThrift
	ContractGraphQL    = model.ContractGraphQL
	ContractTopic      = model.ContractTopic
	ContractWS         = model.ContractWS
	ContractEnv        = model.ContractEnv
	ContractOpenAPI    = model.ContractOpenAPI
	ContractDependency = model.ContractDependency
	ContractDI         = model.ContractDI
)

// Role 表示契约在调用关系中的角色。
type Role = model.Role

const (
	RoleProvider = model.RoleProvider
	RoleConsumer = model.RoleConsumer
)

// Contract 描述一个本地或跨文件的契约事实。
type Contract = model.Contract

// Registry 按 ID、角色、文件和作用域索引契约。
type Registry = model.Registry

// NewRegistry 创建空契约注册表。
func NewRegistry() *Registry {
	return model.NewRegistry()
}

// MakeContractID 使用 ToNode 生成规范契约 ID。
func MakeContractID(source ContractType, name, method, typeName, pkg string) string {
	return model.MakeContractID(source, name, method, typeName, pkg)
}

// MakeHTTPContractID 返回 HTTP 契约 ID、规范路径和路径参数名。
func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	return model.MakeHTTPContractID(method, rawPath)
}

// Extractor 是旧的全局注册式契约提取器接口。
type Extractor interface {
	Extract(filePath string, src []byte, store memstore.Store) []Contract
	SupportedLanguages() []string
}

var globalExtractors []Extractor

// RegisterExtractor 注册旧式全局契约提取器。
func RegisterExtractor(e Extractor) {
	if e != nil {
		globalExtractors = append(globalExtractors, e)
	}
}

// ExtractAll 调用旧式全局契约提取器。
func ExtractAll(filePath string, src []byte, store memstore.Store) []Contract {
	var all []Contract
	for _, e := range globalExtractors {
		all = append(all, e.Extract(filePath, src, store)...)
	}
	return all
}
