import itertools
import sqlite3
import sys
from collections import Counter


left, right = sys.argv[1:3]
db1 = sqlite3.connect("file:" + left + "?mode=ro", uri=True)
db2 = sqlite3.connect("file:" + right + "?mode=ro", uri=True)


def columns(db, table):
    return [row[1] for row in db.execute("pragma table_info(" + table + ")")]


for table in ("nodes", "edges"):
    names = [name for name in columns(db1, table) if name != "meta"]
    query = "select " + ",".join(names) + " from " + table + " order by id"
    rows1, rows2 = db1.execute(query), db2.execute(query)
    differing_ids = 0
    differing_values = 0
    examples = []
    for a, b in itertools.zip_longest(rows1, rows2):
        if a is None or b is None:
            differing_ids += 1
            if len(examples) < 8:
                examples.append(("row-count", a and a[0], b and b[0]))
            continue
        if a[0] != b[0]:
            differing_ids += 1
            if len(examples) < 8:
                examples.append(("id", a[0], b[0]))
            continue
        changed = [names[i] for i, (x, y) in enumerate(zip(a, b)) if x != y]
        if changed:
            differing_values += 1
            if len(examples) < 8:
                examples.append((a[0], changed, a[1:5], b[1:5]))
    print(table, "row_id_mismatches", differing_ids, "scalar_different_rows", differing_values, flush=True)

edge_names = [name for name in columns(db1, "edges") if name not in ("id", "meta")]
edge_select = "select " + ",".join(edge_names) + " from edges"
edges1 = Counter(db1.execute(edge_select))
edges2 = Counter(db2.execute(edge_select))
only1, only2 = edges1 - edges2, edges2 - edges1
print(
    "edges_without_surrogate_id_or_meta",
    "baseline_only",
    sum(only1.values()),
    "optimized_only",
    sum(only2.values()),
    flush=True,
)
origin_index, kind_index = edge_names.index("origin"), edge_names.index("kind")
origin1, origin2 = Counter(), Counter()
kind1, kind2 = Counter(), Counter()
for row, count in only1.items():
    origin1[row[origin_index]] += count
    kind1[row[kind_index]] += count
for row, count in only2.items():
    origin2[row[origin_index]] += count
    kind2[row[kind_index]] += count
print(
    "edge_difference_origins",
    "baseline_only",
    dict(origin1),
    "optimized_only",
    dict(origin2),
    flush=True,
)
print(
    "edge_difference_kinds",
    "baseline_only",
    dict(kind1),
    "optimized_only",
    dict(kind2),
    flush=True,
)

db1.close()
db2.close()
