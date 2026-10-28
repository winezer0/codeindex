package graph_sqlite

import (
	"context"
	"database/sql"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

const (
	storageObjectIndex         = "index"
	storageMemoryPath          = ":memory:"
	storageWALSuffix           = "-wal"
	storageMissingDBStatTable  = "no such table: dbstat"
	storageMissingDBStatModule = "no such module: dbstat"
	storageVCSRevision         = "vcs.revision"
	storageVCSModified         = "vcs.modified"

	storageDBStatSQL  = `SELECT d.name, COALESCE(m.type,'internal'), COALESCE(m.tbl_name,''), COUNT(*), SUM(d.pgsize), COALESCE(m.sql,'')='' FROM dbstat d LEFT JOIN sqlite_master m ON m.name=d.name GROUP BY d.name ORDER BY SUM(d.pgsize) DESC, d.name`
	storageObjectsSQL = `SELECT name, type, tbl_name FROM sqlite_master WHERE type IN ('table','index') ORDER BY name`
)

// StorageObject reports allocated pages for one table, index or SQLite internal object.
type StorageObject struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Table     string  `json:"table"`
	Pages     int64   `json:"pages"`
	Bytes     int64   `json:"bytes"`
	Automatic bool    `json:"automatic"`
	Percent   float64 `json:"percent"`
}

// StorageIndexState links a baseline to the repository revision and analysis configuration.
type StorageIndexState struct {
	ScopeID                  string `json:"scope_id"`
	IndexedSHA               string `json:"indexed_sha"`
	Dirty                    bool   `json:"dirty"`
	IndexedAt                int64  `json:"indexed_at"`
	WorkspaceFingerprint     string `json:"workspace_fingerprint"`
	AnalysisContractSnapshot string `json:"analysis_contract_snapshot"`
}

// StorageTable reports the exact number of rows in one persisted table.
type StorageTable struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// StorageStats is a read-transaction snapshot; file sizes are sampled immediately afterward.
// WAL bytes are physical log bytes, not additional live object allocation.
type StorageStats struct {
	ReadBenchmarks      []StorageReadBenchmark `json:"read_benchmarks,omitempty"`
	Path                string                 `json:"path"`
	FilesystemSampledAt time.Time              `json:"filesystem_sampled_at"`
	CollectedAt         time.Time              `json:"collected_at"`
	SchemaVersion       int                    `json:"schema_version"`
	IdentityVersion     int                    `json:"identity_version"`
	SearchIndexVersion  int                    `json:"search_index_version"`
	DatabaseBytes       int64                  `json:"database_bytes"`
	WALBytes            int64                  `json:"wal_bytes"`
	PageSize            int64                  `json:"page_size"`
	PageCount           int64                  `json:"page_count"`
	FreelistCount       int64                  `json:"freelist_count"`
	IndexNames          []string               `json:"index_names"`
	IndexCount          int                    `json:"index_count"`
	CodeRevision        string                 `json:"code_revision,omitempty"`
	CodeModified        string                 `json:"code_modified,omitempty"`
	IndexedScopes       []StorageIndexState    `json:"indexed_scopes"`
	Tables              []StorageTable         `json:"tables"`
	Objects             []StorageObject        `json:"objects"`
	DBStatSupported     bool                   `json:"dbstat_supported"`
	DBStatUnavailable   string                 `json:"dbstat_unavailable,omitempty"`
	UnattributedBytes   int64                  `json:"unattributed_bytes"`
}

// CollectStorageStats collects logical space, exact row counts and optional dbstat allocations.
// It does not checkpoint, vacuum, modify the schema or open a second connection.
func (s *Store) CollectStorageStats(ctx context.Context) (StorageStats, error) {
	result := StorageStats{Path: s.dbPath, CollectedAt: time.Now().UTC(), IndexNames: []string{}, Tables: []StorageTable{}, Objects: []StorageObject{}}
	if err := contextErr(ctx); err != nil {
		return result, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback() //nolint:errcheck // read-only snapshot
	if err := tx.QueryRowContext(ctx, `SELECT schema_version, identity_version, search_index_version FROM codeindex_meta WHERE id=1`).Scan(&result.SchemaVersion, &result.IdentityVersion, &result.SearchIndexVersion); err != nil {
		return result, err
	}
	for _, item := range []struct {
		query string
		value *int64
	}{
		{`PRAGMA page_size`, &result.PageSize}, {`PRAGMA page_count`, &result.PageCount}, {`PRAGMA freelist_count`, &result.FreelistCount},
	} {
		if err := tx.QueryRowContext(ctx, item.query).Scan(item.value); err != nil {
			return result, err
		}
	}
	if err := collectStorageTables(ctx, tx, &result); err != nil {
		return result, err
	}
	if err := collectStorageObjects(ctx, tx, &result); err != nil {
		return result, err
	}
	if err := collectStorageProvenance(ctx, tx, &result); err != nil {
		return result, err
	}
	result.IndexCount = len(result.IndexNames)
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case storageVCSRevision:
				result.CodeRevision = setting.Value
			case storageVCSModified:
				result.CodeModified = setting.Value
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	result.FilesystemSampledAt = time.Now().UTC()
	if s.dbPath != storageMemoryPath && s.dbPath != "" {
		info, err := os.Stat(s.dbPath)
		if err != nil {
			return result, err
		}
		result.DatabaseBytes = info.Size()
		info, err = os.Stat(s.dbPath + storageWALSuffix)
		if err == nil {
			result.WALBytes = info.Size()
		} else if !os.IsNotExist(err) {
			return result, err
		}
	}
	return result, nil
}

// collectStorageTables enumerates trusted schema names before issuing bounded row-count reads.
func collectStorageTables(ctx context.Context, tx *sql.Tx, result *StorageStats) error {
	rows, err := tx.QueryContext(ctx, storageObjectsSQL)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name, kind, table string
		if err := rows.Scan(&name, &kind, &table); err != nil {
			_ = rows.Close()
			return err
		}
		if kind == storageObjectIndex {
			result.IndexNames = append(result.IndexNames, name)
		} else {
			result.Tables = append(result.Tables, StorageTable{Name: name})
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for i := range result.Tables {
		query := `SELECT COUNT(*) FROM "` + strings.ReplaceAll(result.Tables[i].Name, `"`, `""`) + `"`
		if err := tx.QueryRowContext(ctx, query).Scan(&result.Tables[i].Rows); err != nil {
			return err
		}
	}
	return nil
}

// collectStorageObjects reports unavailable dbstat explicitly and propagates other query failures.
func collectStorageObjects(ctx context.Context, tx *sql.Tx, result *StorageStats) error {
	rows, err := tx.QueryContext(ctx, storageDBStatSQL)
	if err != nil {
		if strings.Contains(err.Error(), storageMissingDBStatTable) || strings.Contains(err.Error(), storageMissingDBStatModule) {
			result.DBStatUnavailable = err.Error()
			return nil
		}
		return err
	}
	defer rows.Close()
	result.DBStatSupported = true
	result.UnattributedBytes = result.PageSize * result.PageCount
	for rows.Next() {
		var item StorageObject
		if err := rows.Scan(&item.Name, &item.Type, &item.Table, &item.Pages, &item.Bytes, &item.Automatic); err != nil {
			return err
		}
		item.Automatic = item.Type == storageObjectIndex && item.Automatic
		result.Objects = append(result.Objects, item)
		if result.PageCount > 0 {
			result.Objects[len(result.Objects)-1].Percent = float64(item.Bytes) * 100 / float64(result.PageSize*result.PageCount)
		}
		result.UnattributedBytes -= item.Bytes
	}
	sort.Strings(result.IndexNames)
	return rows.Err()
}

// collectStorageProvenance reads recorded index inputs within the same logical snapshot.
func collectStorageProvenance(ctx context.Context, tx *sql.Tx, result *StorageStats) error {
	result.IndexedScopes = []StorageIndexState{}
	rows, err := tx.QueryContext(ctx, `SELECT scope_id,indexed_sha,dirty,indexed_at,workspace_fp,analysis_contract_snapshot FROM code_scopes WHERE indexed_at IS NOT NULL ORDER BY scope_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item StorageIndexState
		if err := rows.Scan(&item.ScopeID, &item.IndexedSHA, &item.Dirty, &item.IndexedAt, &item.WorkspaceFingerprint, &item.AnalysisContractSnapshot); err != nil {
			return err
		}
		result.IndexedScopes = append(result.IndexedScopes, item)
	}
	return rows.Err()
}
