"""Write a recovery receipt's assertions and its outstanding scenarios to the job summary.

Usage: python3 summarize-receipt.py <receipt.json> <heading>

It lists every assertion that ran with its result, and then everything the
receipt says was not attempted on this system, so an unexercised scenario stays
visible in the run summary and is never read as a pass.
"""
import json
import os
import sys

path, heading = sys.argv[1], sys.argv[2]
lines = ["## " + heading, ""]
try:
    with open(path, encoding="utf-8") as f:
        receipt = json.load(f)
except OSError as error:
    lines += ["No receipt was written: " + str(error), ""]
    receipt = None

if receipt is not None:
    stages = receipt.get("stages", [])
    passed = [s for s in stages if s.get("passed")]
    lines += [
        "Evidence: " + str(receipt.get("evidence", "not stated")),
        "",
        "Overall: " + ("passed" if receipt.get("passed") else "FAILED") + ", " + str(len(passed)) + " of " + str(len(stages)) + " assertions passed.",
        "",
        "| Assertion | Result |",
        "|---|---|",
    ]
    for s in stages:
        lines.append("| " + str(s.get("name", "")).replace("|", "/") + " | " + ("passed" if s.get("passed") else "FAILED") + " |")
    lines += ["", "Outstanding, not exercised on this system:", ""]
    outstanding = receipt.get("notAttempted", [])
    lines += ["- " + str(item) for item in outstanding] or ["- none"]
    lines.append("")

text = "\n".join(lines)
target = os.environ.get("GITHUB_STEP_SUMMARY")
if target:
    with open(target, "a", encoding="utf-8") as f:
        f.write(text + "\n")
print(text)
