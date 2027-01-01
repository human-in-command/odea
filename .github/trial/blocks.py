"""Prints the first bash block that follows MARKER in FILE, without its indentation."""

import re
import sys
import textwrap

text = open(sys.argv[1], encoding="utf-8").read()
start = text.index(sys.argv[2])
block = re.search(r"^( *)```bash\n(.*?)^ *```", text[start:], re.S | re.M)
print(textwrap.dedent(block.group(2)))
