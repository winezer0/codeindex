import hashlib
import json
import sqlite3
import sys


def normalize(value):
    return {"bytes": value.hex()} if isinstance(value, bytes) else value


def digest(path, table, order):
    db = sqlite3.connect("file:" + path + "?mode=ro", uri=True)
    columns = [row[1] for row in db.execute("pragma table_info(" + table + ")")]
    selected = [column for column in columns if column != "id" or table == "nodes"]
    cursor = db.execute(
        "select " + ",".join(selected) + " from " + table + " order by " + order
    )
    count = 0
    digest = hashlib.sha256()
    for row in cursor:
        payload = json.dumps(
            [normalize(value) for value in row],
            separators=(",", ":"),
            ensure_ascii=False,
        ).encode()
        digest.update(len(payload).to_bytes(8, "big"))
        digest.update(payload)
        count += 1
    db.close()
    return count, digest.hexdigest()


left, right = sys.argv[1:3]
for table, order in (
    ("nodes", "id"),
    (
        "edges",
        "from_id,to_id,kind,file_path,line,source_col,relation_identity,origin,alias,arg_count,vias,meta",
    ),
):
    baseline = digest(left, table, order)
    optimized = digest(right, table, order)
    print(
        table,
        "baseline",
        baseline,
        "optimized",
        optimized,
        "identical",
        baseline == optimized,
    )

db = sqlite3.connect("file:" + left + "?mode=ro", uri=True)
db.execute("attach database ? as optimized", (right,))
for table in ("nodes", "edges"):
    columns = [row[1] for row in db.execute("pragma main.table_info(" + table + ")")]
    selected = [column for column in columns if column != "id" or table == "nodes"]
    names = ",".join(selected)
    for source, target in (("main", "optimized"), ("optimized", "main")):
        count = db.execute(
            "select count(*) from (select " + names + " from " + source + "." + table
            + " except select " + names + " from " + target + "." + table + ")"
        ).fetchone()[0]
        print(table, source + "_only_distinct_rows", count)
db.close()
