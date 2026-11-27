import sqlite3
import sys


left, right = sys.argv[1:3]
db1 = sqlite3.connect("file:" + left + "?mode=ro", uri=True)
db2 = sqlite3.connect("file:" + right + "?mode=ro", uri=True)
for table in ("nodes", "edges"):
    ids1 = {row[0] for row in db1.execute("select id from " + table)}
    ids2 = {row[0] for row in db2.execute("select id from " + table)}
    only1, only2 = ids1 - ids2, ids2 - ids1
    print(table, "counts", len(ids1), len(ids2), "only_baseline", len(only1), "only_optimized", len(only2))
    print(table, "baseline_sample", list(only1)[:5], "optimized_sample", list(only2)[:5])
db1.close()
db2.close()
