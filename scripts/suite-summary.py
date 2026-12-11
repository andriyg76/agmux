#!/usr/bin/env python3
"""suite-summary.py DIR TITLE: one summary of zmx's own suites run against zmx and against agmux, the same on every OS.

DIR holds <suite>-zmx.xml and <suite>-agmux.xml (JUnit: bats on Linux, Pester on Windows) and, optionally,
check-zmx.log and check-agmux.log (agterm's check.py). Writes DIR/summary.md: per suite passed / failed / skipped on
each side, then every test whose outcome differs between the sides. Exits 1 when a test zmx passes does not pass
on agmux: the API gate. agmux passing what zmx fails is reported, not gated.
"""
import glob
import os
import re
import sys
import xml.etree.ElementTree as ET


def junit(path):
    out = {}
    for tc in ET.parse(path).getroot().iter("testcase"):
        name = " / ".join(x for x in (tc.get("classname"), tc.get("name")) if x)
        if tc.find("failure") is not None or tc.find("error") is not None:
            out[name] = "fail"
        elif tc.find("skipped") is not None:
            out[name] = "skip"
        else:
            out[name] = "pass"
    return out


def checklog(path):
    out = {}
    with open(path, errors="replace") as f:
        for line in f:
            m = re.match(r"^(PASS|FAIL) ([^:]*[^: ])", line)
            if m:
                out[m.group(2)] = m.group(1).lower()
    return out


def main():
    d, title = sys.argv[1], sys.argv[2]
    suites = {}
    for path in sorted(glob.glob(os.path.join(d, "*-zmx.xml")) + glob.glob(os.path.join(d, "check-zmx.log"))):
        suite = os.path.basename(path).rsplit("-zmx.", 1)[0]
        read = junit if path.endswith(".xml") else checklog
        other = path.replace("-zmx.", "-agmux.")
        suites[suite] = (read(path), read(other) if os.path.exists(other) else {})
    count = lambda r: "%d / %d / %d" % tuple(sum(1 for v in r.values() if v == k) for k in ("pass", "fail", "skip"))
    lines = ["## %s" % title, "", "| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |",
             "|---|---|---|"]
    diffs, regressions = [], []
    for suite, (z, a) in suites.items():
        lines.append("| %s (%d tests) | %s | %s |" % (suite, len(z), count(z), count(a)))
        for name in sorted(set(z) | set(a)):
            if z.get(name) != a.get(name):
                diffs.append("| %s: %s | %s | %s |" % (suite, name, z.get(name, "missing"), a.get(name, "missing")))
                if z.get(name) == "pass":
                    regressions.append("%s: %s" % (suite, name))
    lines += ["", "Tests whose outcome differs:", ""]
    lines += ["| test | zmx | agmux |", "|---|---|---|"] + diffs if diffs else ["none"]
    text = "\n".join(lines) + "\n"
    with open(os.path.join(d, "summary.md"), "w") as f:
        f.write(text)
    print(text)
    if regressions:
        print("API gate: %d test(s) zmx passes fail on agmux:\n  %s" % (len(regressions), "\n  ".join(regressions)))
        return 1
    if not suites:
        print("API gate: no suite results in %s" % d)
        return 1
    return 0


sys.exit(main())
