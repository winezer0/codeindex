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
//     constraint over (from_id, to_id, kind, file_path, line, source_col, arg_count, alias, relation_identity) -- the
//     logical edge key the in-memory store uses for dedup. Conflict updates
//     use the final write's mutable attributes and merge provenance channels,
//     matching the in-memory overwrite semantics.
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
//     nodes_by_name      -- exact name lookup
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
    unit_id       TEXT NOT NULL DEFAULT '',
    unit_kind     TEXT NOT NULL DEFAULT '',
    workspace_id  TEXT NOT NULL DEFAULT '',
    project_id    TEXT NOT NULL DEFAULT '.',
    scope_id      TEXT NOT NULL DEFAULT '',
    type_name     TEXT NOT NULL DEFAULT '',
    ecosys        TEXT NOT NULL DEFAULT '',
    arg_count     TEXT,
    signature     TEXT,
    visibility    TEXT,
    doc           TEXT,
    meta          BLOB,
    access_boundaries_json BLOB,
    access_boundary_state TEXT NOT NULL DEFAULT 'unknown'
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS nodes_by_name ON nodes(name);
CREATE INDEX IF NOT EXISTS nodes_by_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS nodes_by_file ON nodes(file_path);
CREATE INDEX IF NOT EXISTS nodes_by_unit_name ON nodes(scope_id, project_id, language, unit_id, name) WHERE unit_id <> '';
CREATE INDEX IF NOT EXISTS nodes_by_scope_unit ON nodes(scope_id, project_id, unit_id) WHERE unit_id <> '';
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
    source_col       INTEGER NOT NULL DEFAULT 0,
    origin           TEXT NOT NULL DEFAULT '',
    cross_repo       INTEGER NOT NULL DEFAULT 0,
    vias             TEXT NOT NULL DEFAULT '[]',
    alias            TEXT NOT NULL DEFAULT '',
    arg_count        TEXT NOT NULL DEFAULT '',
    relation_identity TEXT NOT NULL DEFAULT '',
    meta             BLOB,
    UNIQUE(from_id, to_id, kind, file_path, line, source_col, arg_count, alias, relation_identity)
);

CREATE INDEX IF NOT EXISTS edges_by_from ON edges(from_id, kind);
CREATE INDEX IF NOT EXISTS edges_by_to   ON edges(to_id, kind);
-- edges_by_kind backs EdgesByKind / EdgesByKinds (resolver whole-graph
-- passes probe single persisted kinds like provides on every file save);
-- without it those are full edges-table scans — edges_by_from/to lead
-- with an id column and the partial edges_external index only covers
-- its own predicate.
CREATE INDEX IF NOT EXISTS edges_by_kind ON edges(kind);

CREATE TABLE IF NOT EXISTS edge_candidate_targets (
    edge_id           INTEGER NOT NULL,
    target_id         TEXT NOT NULL,
    candidate_ordinal INTEGER NOT NULL,
    PRIMARY KEY (edge_id, target_id),
    FOREIGN KEY (edge_id) REFERENCES edges(id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS edge_candidates_by_target ON edge_candidate_targets(target_id, edge_id);

CREATE TRIGGER IF NOT EXISTS edge_candidates_after_insert
AFTER INSERT ON edges BEGIN
    INSERT OR IGNORE INTO edge_candidate_targets(edge_id, target_id, candidate_ordinal)
    SELECT NEW.id, value, CAST(key AS INTEGER) FROM json_each(NEW.meta, '$.candidate_ids') WHERE value IS NOT NULL;
    INSERT OR IGNORE INTO edge_candidate_targets(edge_id, target_id, candidate_ordinal)
    SELECT NEW.id, json_extract(value, '$.candidate_id'), CAST(key AS INTEGER)
    FROM json_each(NEW.meta, '$.candidate_evidence') WHERE json_extract(value, '$.candidate_id') IS NOT NULL;
END;
CREATE TRIGGER IF NOT EXISTS edge_candidates_after_update
AFTER UPDATE OF meta ON edges BEGIN
    DELETE FROM edge_candidate_targets WHERE edge_id=OLD.id;
    INSERT OR IGNORE INTO edge_candidate_targets(edge_id, target_id, candidate_ordinal)
    SELECT NEW.id, value, CAST(key AS INTEGER) FROM json_each(NEW.meta, '$.candidate_ids') WHERE value IS NOT NULL;
    INSERT OR IGNORE INTO edge_candidate_targets(edge_id, target_id, candidate_ordinal)
    SELECT NEW.id, json_extract(value, '$.candidate_id'), CAST(key AS INTEGER)
    FROM json_each(NEW.meta, '$.candidate_evidence') WHERE json_extract(value, '$.candidate_id') IS NOT NULL;
END;
CREATE TRIGGER IF NOT EXISTS edge_candidates_after_delete
AFTER DELETE ON edges BEGIN
    DELETE FROM edge_candidate_targets WHERE edge_id=OLD.id;
END;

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
-- like file_mtimes and the other scoped fact tables.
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

-- constant_values is the per-KindConstant literal-value sidecar: one row
-- per constant whose RHS is a string / numeric literal, keyed by scope_id + node_id
-- (the scoped join key back to nodes.id). Lifting the value out of the JSON Meta
-- blob keeps it queryable (and out of the every-node-load decode path) so
-- the resolver can dereference a const-identifier dispatch name to its
-- value across files. file_path scopes per-file eviction on reindex;
-- scope_id scopes per-project wipes. WITHOUT ROWID — the PK index IS the
-- table, like file_mtimes.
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
    import_site_id        TEXT NOT NULL DEFAULT '',
    raw_import_path       TEXT NOT NULL DEFAULT '',
    import_path           TEXT NOT NULL,
    local_name            TEXT NOT NULL DEFAULT '',
    imported_name         TEXT NOT NULL DEFAULT '',
    exported_name         TEXT NOT NULL DEFAULT '',
    declared_package_name TEXT NOT NULL DEFAULT '',
    unit_hint_kind        TEXT NOT NULL DEFAULT '',
    unit_hint_module_id   TEXT NOT NULL DEFAULT '',
    unit_hint_logical_path TEXT NOT NULL DEFAULT '',
    unit_hint_display_name TEXT NOT NULL DEFAULT '',
    target_unit_id        TEXT NOT NULL DEFAULT '',
    candidate_unit_ids    TEXT NOT NULL DEFAULT '[]',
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
CREATE INDEX IF NOT EXISTS import_bindings_by_target_unit ON import_bindings(scope_id, project_id, target_unit_id) WHERE target_unit_id <> '';
CREATE INDEX IF NOT EXISTS import_bindings_by_file ON import_bindings(scope_id, project_id, file_path, start_line, start_col, binding_ordinal);

CREATE TABLE IF NOT EXISTS import_binding_unit_candidates (
    scope_id         TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    file_path        TEXT NOT NULL,
    start_line       INTEGER NOT NULL,
    start_col        INTEGER NOT NULL,
    binding_ordinal  INTEGER NOT NULL,
    unit_id          TEXT NOT NULL,
    candidate_ordinal INTEGER NOT NULL,
    PRIMARY KEY (scope_id, project_id, file_path, start_line, start_col, binding_ordinal, unit_id),
    FOREIGN KEY (scope_id, project_id, file_path, start_line, start_col, binding_ordinal)
        REFERENCES import_bindings(scope_id, project_id, file_path, start_line, start_col, binding_ordinal)
        ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS import_binding_candidates_by_unit ON import_binding_unit_candidates(scope_id, project_id, unit_id, file_path);

CREATE TRIGGER IF NOT EXISTS import_binding_candidates_after_insert
AFTER INSERT ON import_bindings BEGIN
    INSERT INTO import_binding_unit_candidates(scope_id, project_id, file_path, start_line, start_col, binding_ordinal, unit_id, candidate_ordinal)
    SELECT NEW.scope_id, NEW.project_id, NEW.file_path, NEW.start_line, NEW.start_col, NEW.binding_ordinal, value, CAST(key AS INTEGER)
    FROM json_each(NEW.candidate_unit_ids) WHERE value IS NOT NULL;
END;
CREATE TRIGGER IF NOT EXISTS import_binding_candidates_after_update
AFTER UPDATE OF candidate_unit_ids ON import_bindings BEGIN
    DELETE FROM import_binding_unit_candidates
    WHERE scope_id=OLD.scope_id AND project_id=OLD.project_id AND file_path=OLD.file_path
      AND start_line=OLD.start_line AND start_col=OLD.start_col AND binding_ordinal=OLD.binding_ordinal;
    INSERT INTO import_binding_unit_candidates(scope_id, project_id, file_path, start_line, start_col, binding_ordinal, unit_id, candidate_ordinal)
    SELECT NEW.scope_id, NEW.project_id, NEW.file_path, NEW.start_line, NEW.start_col, NEW.binding_ordinal, value, CAST(key AS INTEGER)
    FROM json_each(NEW.candidate_unit_ids) WHERE value IS NOT NULL;
END;
CREATE TRIGGER IF NOT EXISTS import_binding_candidates_after_delete
AFTER DELETE ON import_bindings BEGIN
    DELETE FROM import_binding_unit_candidates
    WHERE scope_id=OLD.scope_id AND project_id=OLD.project_id AND file_path=OLD.file_path
      AND start_line=OLD.start_line AND start_col=OLD.start_col AND binding_ordinal=OLD.binding_ordinal;
END;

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

`
