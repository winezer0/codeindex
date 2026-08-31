package graph_sqlite

// schemaSQL is the canonical DDL applied on Open. Statements are
// idempotent (IF NOT EXISTS) so they run cleanly against a fresh DB
// and against an existing one.
//
// Schema choices
//
//   - nodes.id is the primary key; INSERT OR REPLACE on the id column
//     gives idempotent re-adds with last-write-wins on every other
//     column, matching the in-memory store's behaviour.
//
//   - edges has a synthetic INTEGER PRIMARY KEY plus a UNIQUE
//     constraint over (from_id, to_id, kind, file_path, line, arg_count, alias) -- the
//     logical edge key the in-memory store uses for dedup. INSERT OR
//     IGNORE on that constraint matches the in-memory "second AddEdge
//     for the same key is a no-op" semantics.
//
//   - meta is a JSON document (see meta_json.go). nil / empty Meta is
//     stored as NULL. Universal, hot-read node keys are promoted to
//     their own nullable columns (signature / visibility / doc): they are
//     stripped from the JSON blob on write and restored into Meta on read,
//     so the in-memory map is unchanged. A NULL column means "not set".
//     The current schema is authoritative; databases with another contract
//     version are rejected and must be rebuilt.
//
//   - Secondary indexes mirror the in-memory store's hot lookup paths:
//     nodes_by_name      -- exact name lookup and NodeQuery name filtering
//     nodes_by_kind      -- stats (group-by-kind)
//     nodes_by_file      -- GetFileNodes, EvictFile
//     nodes_by_repo      -- NodeQuery repository filtering, RepoStats, EvictRepo
//     (partial index -- empty repo_prefix is
//     the common case and indexing it would
//     be pure overhead)
//     nodes_by_scoped_qual -- QualName lookup within a workspace/repo/project/language
//     scope, allowing repeated local symbol names and different repos to coexist
//     edges_by_from      -- getOutEdges (kind included so RemoveEdge
//     can probe by (from, kind) without a
//     second hop)
//     edges_by_to        -- GetInEdges
const schemaSQL = `
CREATE TABLE IF NOT EXISTS codeindex_meta (
    id                   INTEGER PRIMARY KEY CHECK (id = 1),
    schema_version       INTEGER NOT NULL,
    identity_version     INTEGER NOT NULL,
    search_index_version INTEGER NOT NULL
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS nodes (
    id            TEXT PRIMARY KEY,
    kind          TEXT NOT NULL,
    name          TEXT NOT NULL,
    qual_name     TEXT NOT NULL DEFAULT '',
    file_path     TEXT NOT NULL,
    start_line    INTEGER NOT NULL DEFAULT 0,
    start_col     INTEGER NOT NULL DEFAULT 0,
    end_line      INTEGER NOT NULL DEFAULT 0,
    end_col       INTEGER NOT NULL DEFAULT 0,
    language      TEXT NOT NULL DEFAULT '',
    module_class       INTEGER NOT NULL DEFAULT 0,
    resolution_state   INTEGER NOT NULL DEFAULT 0,
    declaration_origin INTEGER NOT NULL DEFAULT 0,
    boundary_kind      INTEGER NOT NULL DEFAULT 0,
    repo_prefix   TEXT NOT NULL DEFAULT '',
    pkg_name      TEXT NOT NULL DEFAULT '',
    workspace_id  TEXT NOT NULL DEFAULT '',
    project_id    TEXT NOT NULL DEFAULT '.',
    scope_id      TEXT NOT NULL DEFAULT '',
    type_name     TEXT NOT NULL DEFAULT '',
    ecosys        TEXT NOT NULL DEFAULT '',
    arg_count     TEXT,
    signature     TEXT,
    visibility    TEXT,
    doc           TEXT,
    meta          BLOB
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS nodes_by_name ON nodes(name);
CREATE INDEX IF NOT EXISTS nodes_by_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS nodes_by_file ON nodes(file_path);
CREATE INDEX IF NOT EXISTS nodes_by_repo ON nodes(repo_prefix) WHERE repo_prefix <> '';

CREATE TABLE IF NOT EXISTS code_scopes (
    scope_id         TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL DEFAULT '',
    repo_prefix      TEXT NOT NULL DEFAULT '',
    project_id       TEXT NOT NULL DEFAULT '.',
    UNIQUE (workspace_id, repo_prefix, project_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS code_scopes_by_repository ON code_scopes(workspace_id, repo_prefix, project_id);

CREATE TABLE IF NOT EXISTS edges (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    from_id          TEXT NOT NULL,
    to_id            TEXT NOT NULL,
    kind             TEXT NOT NULL,
    target_module_class INTEGER NOT NULL DEFAULT 0,
    resolution_state   INTEGER NOT NULL DEFAULT 0,
    target_relation    INTEGER NOT NULL DEFAULT 0,
    resolution_evidence INTEGER NOT NULL DEFAULT 0,
    boundary_kind      INTEGER NOT NULL DEFAULT 0,
    file_path        TEXT NOT NULL DEFAULT '',
    line             INTEGER NOT NULL DEFAULT 0,
    origin           TEXT NOT NULL DEFAULT '',
    cross_repo       INTEGER NOT NULL DEFAULT 0,
    vias             TEXT NOT NULL DEFAULT '[]',
    alias            TEXT NOT NULL DEFAULT '',
    arg_count        TEXT NOT NULL DEFAULT '',
    meta             BLOB,
    UNIQUE(from_id, to_id, kind, file_path, line, arg_count, alias)
);

CREATE INDEX IF NOT EXISTS edges_by_from ON edges(from_id, kind);
CREATE INDEX IF NOT EXISTS edges_by_to   ON edges(to_id, kind);
-- edges_by_kind backs EdgesByKind / EdgesByKinds (resolver whole-graph
-- passes probe single kinds like provides/imports on every file save);
-- without it those are full edges-table scans — edges_by_from/to lead
-- with an id column and the partial edges_external index only covers
-- its own predicate.
CREATE INDEX IF NOT EXISTS edges_by_kind ON edges(kind);

CREATE TABLE IF NOT EXISTS file_mtimes (
    scope_id    TEXT NOT NULL,
    repo_prefix TEXT NOT NULL DEFAULT '',
    file_path   TEXT NOT NULL,
    mtime_ns    INTEGER NOT NULL,
    PRIMARY KEY (scope_id, file_path)
) WITHOUT ROWID;

-- repo_index_state records per-repo freshness provenance written at the
-- end of a (re)index: the git revision + dirty flag the graph reflects,
-- the Merkle workspace fingerprint (Tree.Root) that gates global-pass
-- short-circuiting, node/edge counts for the index-plausibility baseline,
-- and the JSON per-language extractor versions that produced the graph.
-- One row per scope_id; WITHOUT ROWID — the PK index IS the table,
-- like file_mtimes / clone_shingles.
CREATE TABLE IF NOT EXISTS repo_index_state (
    scope_id           TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL DEFAULT '',
    repo_prefix        TEXT NOT NULL DEFAULT '',
    project_id         TEXT NOT NULL DEFAULT '.',
    indexed_sha        TEXT NOT NULL DEFAULT '',
    dirty              INTEGER NOT NULL DEFAULT 0,
    indexed_at         INTEGER NOT NULL DEFAULT 0,
    workspace_fp       TEXT NOT NULL DEFAULT '',
    node_count         INTEGER NOT NULL DEFAULT 0,
    edge_count         INTEGER NOT NULL DEFAULT 0,
    analysis_contract_snapshot TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;

-- clone_shingles is the per-symbol MinHash shingle-set sidecar. Each
-- function/method node's []uint64 shingle set is stored as a little-
-- endian BLOB (8 bytes/elem) keyed by node_id so the maintained clone-
-- detection count-min sketch can be rebuilt after a warm restart from
-- the snapshot instead of re-parsing every body. repo_prefix carries
-- the owning repo so per-repo reseeds (SELECT … WHERE repo_prefix = ?)
-- and per-repo wipes don't clobber other repos' shingle sets. node_id
-- scope_id + node_id is the PK (the scoped join key back to nodes.id); like file_mtimes this is a
-- WITHOUT ROWID sidecar so the PK index IS the table.
-- constant_values is the per-KindConstant literal-value sidecar: one row
-- per constant whose RHS is a string / numeric literal, keyed by scope_id + node_id
-- (the scoped join key back to nodes.id). Lifting the value out of the JSON Meta
-- blob keeps it queryable (and out of the every-node-load decode path) so
-- the resolver can dereference a const-identifier dispatch name to its
-- value across files. file_path scopes per-file eviction on reindex;
-- scope_id scopes per-project wipes. WITHOUT ROWID — the PK index IS the
-- table, like file_mtimes / clone_shingles.
CREATE TABLE IF NOT EXISTS constant_values (
    scope_id      TEXT NOT NULL,
    node_id       TEXT NOT NULL,
    workspace_id  TEXT NOT NULL DEFAULT '',
    repo_prefix   TEXT NOT NULL DEFAULT '',
    file_path     TEXT NOT NULL DEFAULT '',
    value         TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS constant_values_by_file ON constant_values(scope_id, file_path);

CREATE TABLE IF NOT EXISTS import_bindings (
    workspace_id          TEXT NOT NULL DEFAULT '',
    scope_id              TEXT NOT NULL,
    repo_prefix           TEXT NOT NULL DEFAULT '',
    project_id            TEXT NOT NULL,
    file_path             TEXT NOT NULL,
    language              TEXT NOT NULL,
    import_path           TEXT NOT NULL,
    local_name            TEXT NOT NULL DEFAULT '',
    imported_name         TEXT NOT NULL DEFAULT '',
    declared_package_name TEXT NOT NULL DEFAULT '',
    start_line            INTEGER NOT NULL DEFAULT 0,
    start_col             INTEGER NOT NULL DEFAULT 0,
    binding_ordinal       INTEGER NOT NULL DEFAULT 0,
    binding_kind          TEXT NOT NULL DEFAULT '',
    resolution_source     TEXT NOT NULL DEFAULT '',
    origin                TEXT NOT NULL DEFAULT '',
	module_class          INTEGER NOT NULL DEFAULT 0,
	resolution_state      INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (scope_id, project_id, file_path, start_line, start_col, binding_ordinal)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS import_bindings_by_scope ON import_bindings(scope_id, file_path, local_name);
CREATE INDEX IF NOT EXISTS import_bindings_by_local ON import_bindings(scope_id, project_id, file_path, local_name);
CREATE INDEX IF NOT EXISTS import_bindings_by_path ON import_bindings(scope_id, project_id, import_path);
CREATE INDEX IF NOT EXISTS import_bindings_by_file ON import_bindings(scope_id, project_id, file_path, start_line, start_col, binding_ordinal);

-- ref_facts is the resolved-reference sidecar: one row per reference edge
-- that resolved to a concrete target, recording the target + its provenance.
-- Denormalized file_path + lang make "all reference
-- facts originating in file X" a single indexed query (the scope unit for
-- incremental re-resolution and the audit/diff surface). repo_prefix scopes
-- per-scope. PK is (scope_id, from_id, to_id, kind, line) so re-resolving a
-- file replaces its facts in place; WITHOUT ROWID — the PK index IS the table.
CREATE TABLE IF NOT EXISTS ref_facts (
    workspace_id  TEXT NOT NULL DEFAULT '',
    scope_id      TEXT NOT NULL,
    repo_prefix   TEXT NOT NULL DEFAULT '',
    from_id       TEXT NOT NULL,
    to_id         TEXT NOT NULL,
    kind          TEXT NOT NULL,
    ref_name      TEXT NOT NULL DEFAULT '',
    line          INTEGER NOT NULL DEFAULT 0,
    origin        TEXT NOT NULL DEFAULT '',
    candidates    TEXT NOT NULL DEFAULT '',
    file_path     TEXT NOT NULL DEFAULT '',
    lang          TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (scope_id, from_id, to_id, kind, line)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ref_facts_by_file ON ref_facts(scope_id, file_path);
-- ref_facts_by_target backs the reverse lookup ("which files hold a fact
-- resolving TO these symbols") that affected-by re-resolution runs when a
-- file's symbol signatures change. Without it that query is a full
-- ref_facts scan — the PK leads with from_id, not to_id.
CREATE INDEX IF NOT EXISTS ref_facts_by_target ON ref_facts(scope_id, to_id);


-- churn_enrichment is the per-node git-churn sidecar (change A: move
-- enrichment OUT of nodes.meta so the node hot path stops encoding
-- rarely-read data into the blob and get_churn_rate does an indexed read
-- instead of an AllNodes+meta-decode scan). One typed row per enriched
-- file/function/method node, keyed by node_id (join key back to
-- nodes.id); repo_prefix scopes
-- per-repo reseeds/wipes. head_sha/branch/computed_at are file-level only
-- (empty for symbols). WITHOUT ROWID: the PK index IS the table.
CREATE TABLE IF NOT EXISTS churn_enrichment (
    node_id        TEXT NOT NULL,
    scope_id       TEXT NOT NULL,
    repo_prefix    TEXT NOT NULL DEFAULT '',
    commit_count   INTEGER NOT NULL DEFAULT 0,
    age_days       INTEGER NOT NULL DEFAULT 0,
    churn_rate     REAL NOT NULL DEFAULT 0,
    last_author    TEXT NOT NULL DEFAULT '',
    last_commit_at TEXT NOT NULL DEFAULT '',
    head_sha       TEXT NOT NULL DEFAULT '',
    branch         TEXT NOT NULL DEFAULT '',
    computed_at    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS churn_by_scope ON churn_enrichment(scope_id);

-- coverage_enrichment: per-symbol coverage sidecar (change A). Typed
-- columns keyed by node_id; repo_prefix scopes per-repo wipes.
CREATE TABLE IF NOT EXISTS coverage_enrichment (
    node_id      TEXT NOT NULL,
    scope_id     TEXT NOT NULL,
    repo_prefix  TEXT NOT NULL DEFAULT '',
    coverage_pct REAL NOT NULL DEFAULT 0,
    num_stmt     INTEGER NOT NULL DEFAULT 0,
    hit          INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS coverage_by_scope ON coverage_enrichment(scope_id);

-- release_enrichment: per-file "added_in <tag>" sidecar (change A).
CREATE TABLE IF NOT EXISTS release_enrichment (
    node_id     TEXT NOT NULL,
    scope_id    TEXT NOT NULL,
    repo_prefix TEXT NOT NULL DEFAULT '',
    added_in    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS release_by_scope ON release_enrichment(scope_id);

-- blame_enrichment: per-symbol latest-author sidecar (change A).
CREATE TABLE IF NOT EXISTS blame_enrichment (
    node_id     TEXT NOT NULL,
    scope_id    TEXT NOT NULL,
    repo_prefix TEXT NOT NULL DEFAULT '',
    commit_sha  TEXT NOT NULL DEFAULT '',
    email       TEXT NOT NULL DEFAULT '',
    ts          INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS blame_by_scope ON blame_enrichment(scope_id);

`
