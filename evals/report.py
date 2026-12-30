import json
import sys

scores = json.load(sys.stdin)
print("# AI Gateway evaluation\n")
print("| Check | Passed | Rate | Target | Missed case numbers |")
print("|---|---:|---:|---:|---|")
for name, score in scores.items():
    misses = ", ".join(map(str, score["Missed"] or [])) or "—"
    print(f'| {name} | {score["Passed"]}/{score["Total"]} | {score["Rate"]:.0%} | {score["Minimum"]:.0%} | {misses} |')
