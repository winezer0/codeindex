package query

import "errors"

// 预定义错误。
var (
	// ErrEmptySymbol 传入符号为空。
	ErrEmptySymbol = errors.New("empty symbol")
	// ErrUnsupported 底层后端未实现该可选能力。
	ErrUnsupported = errors.New("capability not supported by backend")
)

// NodeNotFoundError 节点未找到错误。
type NodeNotFoundError struct {
	Query string
}

func (e *NodeNotFoundError) Error() string { return "node not found: " + e.Query }
