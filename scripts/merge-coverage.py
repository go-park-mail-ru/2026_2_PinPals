"""Combine unit and subprocess Go coverage by source block."""
import re
import sys
from pathlib import Path

generated = re.compile(r"/(?:mocks/|mock_[^/]+\.go$)|_easyjson\.go$|\.pb\.go$|/docs/[^/]+/docs\.go$")
blocks = {}
for path in sys.argv[2:]:
    with Path(path).open() as profile:
        if not profile.readline().startswith("mode: "):
            raise ValueError(f"{path}: missing coverage mode")
        for record in profile:
            location, count, hits = record.split()
            source = location.split(":", 1)[0]
            if generated.search(source):
                continue
            count = int(count)
            covered = int(hits) > 0
            previous = blocks.get(location)
            if previous is not None and count != previous[0]:
                raise ValueError(f"{location}: inconsistent statement counts")
            blocks[location] = (count, covered or (previous is not None and previous[1]))
if not blocks:
    raise ValueError("coverage profiles contain no application code")
with Path(sys.argv[1]).open("w") as merged:
    merged.write("mode: set\n")
    for location, (count, covered) in sorted(blocks.items()):
        merged.write(f"{location} {count} {int(covered)}\n")
total = sum(count for count, _ in blocks.values())
covered = sum(count for count, hit in blocks.values() if hit)
print(f"Total Go statement coverage (generated code excluded): {100 * covered / total:.2f}% ({covered}/{total})")
if covered * 100 < total * 60:
    sys.exit("Coverage must be at least 60%")
