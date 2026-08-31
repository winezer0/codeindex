// Package graph_store defines the product-grade storage contracts for the
// code graph.
//
// The interfaces are grouped by consumer: core graph reads and writes,
// indexed fact persistence, query aggregations, status and freshness reads,
// and scoped shadow replacement. The package deliberately contains only
// active contracts. Historical churn, coverage, release, and blame sidecars
// were removed because they had no production consumers.
package graph_store
