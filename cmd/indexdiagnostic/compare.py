"""Compare complete persisted facts and diagnostic run measurements after indexing."""

import argparse
import hashlib
import json
import sqlite3
import sys
from collections import Counter
from pathlib import Path

FACT_TABLES = (
    "nodes", "edges", "import_bindings", "import_binding_unit_candidates",
    "constant_values", "node_diagnostic_sets", "edge_candidate_targets", "file_mtimes",
)
JSON_COLUMNS = {"meta", "access_scopes_json", "candidate_unit_ids", "vias", "payload"}


class InvalidUTF8Text(bytes):
    """Keep invalid SQLite TEXT distinct from both valid text and BLOB values."""


def decode_text(raw):
    """Read SQLite text losslessly instead of silently replacing invalid UTF-8."""
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        return InvalidUTF8Text(raw)


def normalized(value, column):
    """Preserve scalar types and array order, canonicalizing only JSON object keys."""
    if isinstance(value, InvalidUTF8Text):
        return {"invalid_utf8_text": value.hex()}
    if value is not None and column in JSON_COLUMNS:
        return {"json": json.loads(value)}
    if isinstance(value, bytes):
        return {"bytes": value.hex()}
    return value


def row_digest(row):
    """Hash every selected field with an unambiguous JSON encoding."""
    raw = json.dumps(row, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(raw).hexdigest()


def table_facts(db, table, edge_ids):
    """Fingerprint full rows, replacing only SQLite surrogate edge identifiers."""
    columns = [row[1] for row in db.execute(f'pragma table_info("{table}")')]
    if not columns:
        raise ValueError(f"Missing fact table: {table}")
    selected = [name for name in columns if table != "edges" or name != "id"]
    counts = Counter()
    invalid_utf8 = Counter()
    for row in db.execute(f'select * from "{table}"'):
        fields = dict(zip(columns, row))
        for name, value in fields.items():
            if isinstance(value, InvalidUTF8Text):
                invalid_utf8[name] += 1
        if table == "edge_candidate_targets":
            fields["edge_id"] = edge_ids[fields["edge_id"]]
        digest = row_digest([(key, normalized(fields[key], key)) for key in selected])
        counts[digest] += 1
        if table == "edges":
            edge_ids[fields["id"]] = digest
    fingerprint = hashlib.sha256()
    for digest, count in sorted(counts.items()):
        fingerprint.update(f"{digest}:{count}\n".encode())
    return counts, fingerprint.hexdigest(), dict(invalid_utf8)


def graph_checks(db):
    """Check database integrity, foreign keys, and canonical graph endpoint existence."""
    print("VERIFY SQLite integrity_check", file=sys.stderr, flush=True)
    integrity = [row[0] for row in db.execute("pragma integrity_check")]
    print("VERIFY foreign keys and graph endpoints", file=sys.stderr, flush=True)
    foreign_keys = list(db.execute("pragma foreign_key_check"))
    return {
        "integrity": integrity,
        "foreign_key_errors": foreign_keys,
        "missing_from": db.execute("select count(*) from edges e left join nodes n on e.from_id=n.id where n.id is null").fetchone()[0],
        "missing_resolved_to": db.execute("select count(*) from edges e left join nodes n on e.to_id=n.id where e.to_id like 'NODE::%' and n.id is null").fetchone()[0],
        "empty_origin": db.execute("select count(*) from edges where origin=''").fetchone()[0],
        "empty_scope": db.execute("select count(*) from nodes where scope_id=''").fetchone()[0],
        "unresolved_nodes": db.execute("select count(*) from nodes where id like 'UNRS::%'").fetchone()[0],
        "persisted_projection_edges": db.execute("select count(*) from edges where kind in ('route_to_handler','method_dispatch_to','accesses_field','covered_by')").fetchone()[0],
        "nodes_by_kind": dict(db.execute("select kind,count(*) from nodes group by kind")),
        "edges_by_kind": dict(db.execute("select kind,count(*) from edges group by kind")),
        "edges_by_origin": dict(db.execute("select origin,count(*) from edges group by origin")),
        "parallel_goroutine_spawns": list(db.execute(
            "select f.name,t.kind,e.line,e.source_col,e.origin from edges e "
            "join nodes f on f.id=e.from_id join nodes t on t.id=e.to_id "
            "where replace(e.file_path,char(92),'/') like '%internal/parallel/parallel.go' and e.kind='spawns' "
            "order by e.line,e.source_col"
        )),
    }


def measurement(database):
    """Read measured counters without including verification cost in indexing time."""
    directory = Path(database).parent
    summary = json.loads((directory / "summary.json").read_text(encoding="utf-8-sig"))
    resources = json.loads((directory / "resources.json").read_text(encoding="utf-8-sig"))
    phases = {}
    for line in (directory / "events.jsonl").read_text(encoding="utf-8-sig").splitlines():
        event = json.loads(line)
        if event["State"] == "completed":
            phases[f'{event["Operation"]}#{event["Execution"]}'] = event["ElapsedMS"]
    return {"summary": summary, "resources": resources, "completed_operations_ms": phases}


def compare(left, right):
    """Return full-fact differences, integrity results, and same-input measurement deltas."""
    report = {"normalization": "JSON object keys only; retain array order and all fact fields; remap SQLite surrogate edge IDs", "tables": {}}
    connections = [sqlite3.connect(Path(path).resolve().as_uri() + "?mode=ro", uri=True) for path in (left, right)]
    try:
        for db in connections:
            db.text_factory = decode_text
            db.execute("pragma cache_size=-65536")
            db.execute("pragma mmap_size=2147483648")
        edge_ids = [{}, {}]
        for table in FACT_TABLES:
            baseline, digest_b, invalid_b = table_facts(connections[0], table, edge_ids[0])
            candidate, digest_o, invalid_o = table_facts(connections[1], table, edge_ids[1])
            report["tables"][table] = {
                "baseline_rows": sum(baseline.values()), "candidate_rows": sum(candidate.values()),
                "baseline_sha256": digest_b, "candidate_sha256": digest_o,
                "baseline_only": sum((baseline - candidate).values()),
                "candidate_only": sum((candidate - baseline).values()), "identical": baseline == candidate,
                "baseline_invalid_utf8_text": invalid_b, "candidate_invalid_utf8_text": invalid_o,
            }
            print(f"VERIFY {table}: identical={baseline == candidate}", file=sys.stderr, flush=True)
        print("VERIFY database and graph integrity", file=sys.stderr, flush=True)
        report["baseline_checks"], report["candidate_checks"] = [graph_checks(db) for db in connections]
        report["all_fact_tables_identical"] = all(item["identical"] for item in report["tables"].values())
    finally:
        for db in connections:
            db.close()
    report["baseline"], report["candidate"] = measurement(left), measurement(right)
    quality_fields = (
        "file_statuses", "stage_statuses", "language_statuses", "diagnostic_counts",
        "unsupported_constructs", "truncated_files",
    )
    report["quality_counts_identical"] = all(
        report["baseline"]["summary"]["Quality"].get(field)
        == report["candidate"]["summary"]["Quality"].get(field)
        for field in quality_fields
    )
    report["deltas_percent"] = {}
    for name, b, o in (
        ("wall_ms", report["baseline"]["summary"]["ElapsedMS"], report["candidate"]["summary"]["ElapsedMS"]),
        ("sampled_cpu_seconds", report["baseline"]["resources"]["SampledCPUSeconds"], report["candidate"]["resources"]["SampledCPUSeconds"]),
        ("job_peak_commit_bytes", report["baseline"]["summary"]["Worker"]["peak_job_commit_bytes"], report["candidate"]["summary"]["Worker"]["peak_job_commit_bytes"]),
        ("database_bytes", report["baseline"]["summary"]["OutputBytes"], report["candidate"]["summary"]["OutputBytes"]),
    ):
        report["deltas_percent"][name] = (o / b - 1) * 100 if b else None
    return report


def main():
    """Write a machine-readable comparison after all timed trials finish."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline")
    parser.add_argument("candidate")
    parser.add_argument("--output")
    args = parser.parse_args()
    report = compare(args.baseline, args.candidate)
    raw = json.dumps(report, ensure_ascii=False, indent=2)
    if args.output:
        Path(args.output).write_text(raw + "\n", encoding="utf-8")
    print(json.dumps({"all_fact_tables_identical": report["all_fact_tables_identical"], "deltas_percent": report["deltas_percent"]}))
    for checks in (report["baseline_checks"], report["candidate_checks"]):
        invalid_counts = ("missing_from", "missing_resolved_to", "empty_origin", "empty_scope", "unresolved_nodes", "persisted_projection_edges")
        if checks["integrity"] != ["ok"] or checks["foreign_key_errors"] or any(checks[key] for key in invalid_counts):
            raise SystemExit("Graph integrity verification failed")


if __name__ == "__main__":
    main()
