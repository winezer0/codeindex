package resolver

func (r *Resolver) clearProvidesForIndex() { r.providesForIdx = nil }

func (r *Resolver) clearReachabilityIndex() { r.reachableDirsByFile = nil }

func (r *Resolver) clearDirIndexes() {
	r.dirIndex = nil
	r.lastDirIndex = nil
}

func (r *Resolver) clearLookupCache() {
	r.nodeByID = nil
	r.nodesByName = nil
	r.nodesByQualName = nil
}

func (r *Resolver) clearDepModuleIndex() {
	r.depModuleIndex = nil
}
