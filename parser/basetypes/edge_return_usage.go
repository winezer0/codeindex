package basetypes

// ReturnUsageOf 获取调用边预设的返回值使用场景标识 TODO  使用 e.MetaReturnUsage替代
// 非调用边、未标记场景或空实例，统一返回空字符串
func ReturnUsageOf(e *Edge) string {
	// 边实例或元数据为空，直接返回空
	if e == nil || e.Meta == nil {
		return ""
	}
	// 从元数据中读取返回值使用场景标记
	s, _ := e.Meta[MetaReturnUsage].(string)
	return s
}

// MetaReturnUsage 获取调用边预设的返回值使用场景标识 新增
// 非调用边、未标记场景或空实例，统一返回空字符串
func (e *Edge) MetaReturnUsage() string {
	// 边实例或元数据为空，直接返回空
	if e == nil || e.Meta == nil {
		return ""
	}
	// 从元数据中读取返回值使用场景标记
	s, _ := e.Meta[MetaReturnUsage].(string)
	return s
}
