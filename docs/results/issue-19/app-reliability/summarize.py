#!/usr/bin/env python3
"""summarize.py LABEL=DIR...: one markdown table per platform from rel.ps1/rel.py rounds (DIR/<round>/rel-<side>.json)."""
import json, os, statistics, sys


def load(d):
    rounds = {}
    for r in sorted(os.listdir(d)):
        for side in ("zmx", "agmux"):
            p = f"{d}/{r}/rel-{side}.json"
            if os.path.exists(p):
                rounds.setdefault(side, []).append(json.load(open(p, encoding="utf-8-sig")))
    return rounds


def med(xs):
    xs = [x for x in xs if x is not None]
    return round(statistics.median(xs)) if xs else "—"


def mem(h, key):
    return h.get(key + "WorkingSetMiB", h.get(key + "RssMiB"))


def rows(rs):
    n = len(rs)
    seq = sum(r["seq"]["cycles"] for r in rs)
    burst = sum(r["burst"]["creates"] for r in rs)
    load = sum(r["load"]["sessions"] for r in rs)
    f = lambda g: sum(g(r) for r in rs)
    return [
        ("**failures**", ""),
        (f"seq: create → output → close, {seq} cycles", f"{f(lambda r: r['seq']['failed'])} failed"),
        (f"burst: {burst} parallel creates", f"{f(lambda r: r['burst']['createFailed'])} failed, "
                                             f"{f(lambda r: r['burst']['unresponsive'])} unresponsive, {f(lambda r: r['burst']['closeFailed'])} close failed"),
        (f"load: {load} sessions × {rs[0]['load']['seconds']} s output", f"{f(lambda r: r['load']['unresponsiveAfter'])} unresponsive after, "
                                             f"{f(lambda r: r['load']['textReadsWithoutOutput'])} of {f(lambda r: r['load']['textReads'])} text reads without output"),
        (f"server restart with {load} live sessions", f"{f(lambda r: r['restart']['sessions'] - r['restart']['inTreeAfter'])} lost, "
                                             f"{f(lambda r: r['restart']['unresponsiveAfter'])} unresponsive"),
        ("processes left after close (seq, burst, cleanup)", str(f(lambda r: r['seq']['leftAfterClose']['processes'] + r['burst']['leftAfterClose']['processes'] + r['cleanup']['left']['processes'] - 3 * r.get('baseline', {}).get('processes', 0)))),
        (f"**timing, ms (median of {n} rounds)**", ""),
        ("session new p50 / max", f"{med(r['seq']['newP50'] for r in rs)} / {max(r['seq']['newMax'] for r in rs)}"),
        ("new → marker output p50 / p95 / max", f"{med(r['seq']['firstOutputP50'] for r in rs)} / {med(r['seq']['firstOutputP95'] for r in rs)} / {max(r['seq']['firstOutputMax'] for r in rs)}"),
        (f"{rs[0]['burst']['creates']} parallel creates, all done", str(med(r['burst']['allCreatedMs'] for r in rs))),
        ("session text under load p50 / p95", f"{med(r['load']['textP50'] for r in rs)} / {med(r['load']['textP95'] for r in rs)}"),
        ("server back up / all sessions answered", f"{med(r['restart']['serverUpMs'] for r in rs)} / {med(r['restart']['allAnsweredMs'] for r in rs)}"),
        ("close all / every process gone", f"{med(r['cleanup']['closeAllMs'] for r in rs)} / {med(r['cleanup']['allGoneMs'] for r in rs)}"),
        (f"**resources, {rs[0]['load']['sessions']} sessions (median)**", ""),
        ("daemon processes / threads, idle", f"{med(r['idle']['daemons'] for r in rs)} / {med(r['idle']['daemonThreads'] for r in rs)}"),
        ("session processes, idle", f"{med(r['idle']['processes'] for r in rs)} ({rs[-1]['idle']['byName']})"),
        ("daemon memory, idle / load, MiB", f"{med(mem(r['idle'], 'daemon') for r in rs)} / {med(mem(r['load']['underLoad'], 'daemon') for r in rs)}"),
        ("all session processes memory, idle / load, MiB", f"{med(mem(r['idle'], 'all') for r in rs)} / {med(mem(r['load']['underLoad'], 'all') for r in rs)}"),
    ]


for arg in sys.argv[1:]:
    label, d = arg.split("=", 1)
    data = load(d)
    z, a = rows(data["zmx"]), rows(data["agmux"])
    print(f"### {label}\n\n| | zmx | agmux |\n|---|---|---|")
    for (k, zv), (_, av) in zip(z, a):
        print(f"| {k} | {zv} | {av} |")
    print()
