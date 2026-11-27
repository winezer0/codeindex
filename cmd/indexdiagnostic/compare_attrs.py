import sqlite3
import sys


left, right = sys.argv[1:3]
db = sqlite3.connect("file:" + left + "?mode=ro", uri=True)
db.execute("attach database ? as optimized", (right,))
for table in ("nodes", "edges"):
    columns = [row[1] for row in db.execute("pragma main.table_info(" + table + ")")]
    diffs = {}
    for column in columns:
        if column == "id" or column == "meta":
            continue
        count = db.execute(
            "select count(*) from main." + table + " a join optimized." + table
            + " b on a.id=b.id where a." + column + " is not b." + column
        ).fetchone()[0]
        if count:
            diffs[column] = count
    print(table, "scalar_column_differences", diffs, flush=True)
db.close()
