
- 2026-07-18: codeindex/indexer3/phase2_resolve.go now skips semantic enrichment entirely when both EnableLSP and EnableSCIP are false. This preserves the enabled semantic path while preventing EnrichAll calls and the semantic enrichment completed log on the fully disabled path.

- 2026-07-18: IndexConfig adds explicit EnableSemanticEnrichment with default 	rue. phase2 now uses this field as the only total switch for semantic enrichment, so EnableLSP=false and EnableSCIP=false no longer imply enrichment is disabled. 	estdata-indexer helper explicitly sets the new field to alse.


## Semantic provider switch consolidation

- `DisableSemanticEnrichment` now skips semantic manager creation and provider registration, not only `EnrichAll`.
- `EnableLSP` and `EnableSCIP` are mapped before manager creation by removing their provider configurations. This avoids health checks and external tool probes for disabled capabilities.
- The negative total switch is kept for zero-value compatibility with existing `IndexConfig` literals.
