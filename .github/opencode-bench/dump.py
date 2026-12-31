"""Print the OpenCode files under a root and the content of every SQLite database."""

import os
import sqlite3
import sys

SKIPPED = {"node_modules", ".npm", "bin", "snapshot"}
SHOWN = ("session", "project", "migration", "credential", "account", "workspace")

root = sys.argv[1]
for folder, folders, files in os.walk(root):
    folders[:] = sorted(name for name in folders if name not in SKIPPED)
    for name in sorted(files):
        path = os.path.join(folder, name)
        if "opencode" not in path[len(root):]:
            continue
        print(f"file {path[len(root):]} {os.path.getsize(path)}")
        if not name.endswith(".db"):
            if name in ("service.json", "auth.json"):
                print("  content", open(path, errors="replace").read()[:600])
            continue
        try:
            base = sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=10)
            tables = [row[0] for row in base.execute("select name from sqlite_master where type='table' order by name")]
            for table in tables:
                count = base.execute(f'select count(*) from "{table}"').fetchone()[0]
                print(f"  table {table} rows={count}")
                if count and any(word in table.lower() for word in SHOWN):
                    cursor = base.execute(f'select * from "{table}" limit 8')
                    columns = [column[0] for column in cursor.description]
                    for row in cursor:
                        print("    ", {key: str(value)[:80] for key, value in zip(columns, row)})
            base.close()
        except sqlite3.Error as error:
            print("  unreadable:", error)
