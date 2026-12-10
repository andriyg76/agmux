#!/usr/bin/env python3
"""bench.py: host cost of zmx vs agmux daemons under the same load.

Usage: bench.py ZMX AGMUX N OUT_DIR [--load-seconds S] [--burst-workers W]

For each implementation, in a fresh ZMX_DIR:
  start     N sequential creates: create command wall time, and time until the program execs
  idle      processes, threads, fds, RSS/PSS of the daemons, daemon CPU over a window, list/screen latency
  load      every session prints ~8.5 KB per 0.1 s from a fork-free bash loop; same metrics plus host CPU
  teardown  one `zmx kill` of all sessions, until every process is gone
  burst     N creates from W parallel workers, until every program has exec'd
The real zmx client does list, screen and kill on both sides, so only the daemon differs.
zmx creates with `zmx attach --detached`, agmux with `agmux new`.
Writes OUT_DIR/bench-N.json and appends OUT_DIR/bench-N.md.
"""
import argparse
import json
import os
import shutil
import statistics
import subprocess
import sys
import time
import socket
import struct
import threading
from concurrent.futures import ThreadPoolExecutor

TICK = os.sysconf("SC_CLK_TCK")
PAGE_KB = os.sysconf("SC_PAGE_SIZE") // 1024

# bash builtins only, no fork at all: the load is the daemon's, and every process spawned is the multiplexer's.
# The pauses read the pty, which nobody types into.
PROGRAM = r'''printf %s "$EPOCHREALTIME" > "$1"
while [ ! -e "$2" ]; do read -t 0.5; done
printf -v L '%0100d' 0; L=${L//0/x}; i=0
while :; do for j in {1..80}; do printf '%s %d\n' "$L" $((i++)); done; read -t 0.1; done'''


def pct(xs, p):
    xs = sorted(xs)
    if not xs:
        return None
    k = (len(xs) - 1) * p / 100
    lo, hi = int(k), min(int(k) + 1, len(xs) - 1)
    return xs[lo] + (xs[hi] - xs[lo]) * (k - lo)


def dist(xs):
    return {"n": len(xs), "p50": pct(xs, 50), "p95": pct(xs, 95), "max": max(xs) if xs else None,
            "mean": statistics.fmean(xs) if xs else None}


class Impl:
    def __init__(self, kind, zmx, agmux, zdir):
        self.kind, self.zmx, self.agmux, self.zdir = kind, zmx, agmux, zdir
        self.daemon_exe = os.path.realpath(zmx if kind == "zmx" else agmux)
        self.env = dict(os.environ, ZMX_DIR=zdir, SHELL="/bin/bash")
        for k in ("ZMX_SESSION", "ZMX_MANAGED", "ZMX_MANAGED_CLAIM", "ZMX_EXIT_FILE", "ZMX_HOLD_UNTIL_ATTACH"):
            self.env.pop(k, None)

    def create(self, name):
        marker = os.path.join(self.zdir, "m", name)
        argv = ["/bin/bash", "-c", PROGRAM, "bench", marker, os.path.join(self.zdir, "go")]
        cmd = [self.zmx, "attach", "--detached", name] if self.kind == "zmx" else [self.agmux, "new", name]
        t0 = time.time()
        r = subprocess.run(cmd + argv, env=self.env, stdin=subprocess.DEVNULL, capture_output=True)
        t1 = time.time()
        if r.returncode != 0:
            raise RuntimeError("create %s: %r" % (name, r.stderr))
        return t0, t1, marker

    def zmx_cli(self, *args):
        t0 = time.time()
        r = subprocess.run([self.zmx, *args], env=self.env, stdin=subprocess.DEVNULL, capture_output=True)
        return time.time() - t0, r


def exec_time(marker, deadline=30):
    end = time.time() + deadline
    while time.time() < end:
        try:
            with open(marker) as f:
                v = f.read().strip()
            if v:
                return float(v)
        except FileNotFoundError:
            pass
        time.sleep(0.005)
    return None


def procs_of(zdir, daemon_exe):
    """Every process that carries this ZMX_DIR: the daemons (by executable) and what runs under them."""
    want = ("ZMX_DIR=" + zdir).encode()
    out = []
    for pid in os.listdir("/proc"):
        if not pid.isdigit():
            continue
        try:
            with open("/proc/%s/environ" % pid, "rb") as f:
                if want not in f.read().split(b"\0"):
                    continue
            exe = os.path.realpath("/proc/%s/exe" % pid)
            out.append((int(pid), exe == daemon_exe))
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            continue
    return out


def proc_stats(pid):
    try:
        with open("/proc/%d/stat" % pid) as f:
            st = f.read().rsplit(")", 1)[1].split()
        # schedstat is in ns and per thread, so every task is summed; utime+stime in /proc/pid/stat are whole
        # 10 ms ticks per process, which rounds each of zmx's many lightly used daemons down to zero
        cpu = 0.0
        for tid in os.listdir("/proc/%d/task" % pid):
            try:
                with open("/proc/%d/task/%s/schedstat" % (pid, tid)) as f:
                    cpu += int(f.read().split()[0]) / 1e9
            except FileNotFoundError:
                pass
        threads = int(st[17])
        rss = int(st[21]) * PAGE_KB
        pss = 0
        with open("/proc/%d/smaps_rollup" % pid) as f:
            for line in f:
                if line.startswith("Pss:"):
                    pss = int(line.split()[1])
        fds = len(os.listdir("/proc/%d/fd" % pid))
        return {"cpu": cpu, "threads": threads, "rss_kb": rss, "pss_kb": pss, "fds": fds}
    except (FileNotFoundError, ProcessLookupError, PermissionError, IndexError):
        return None


def snapshot(impl):
    procs = procs_of(impl.zdir, impl.daemon_exe)
    agg = {"daemons": 0, "others": 0, "threads": 0, "rss_kb": 0, "pss_kb": 0, "fds": 0, "cpu": 0.0,
           "others_rss_kb": 0, "others_pss_kb": 0}
    for pid, is_daemon in procs:
        s = proc_stats(pid)
        if s is None:
            continue
        if is_daemon:
            agg["daemons"] += 1
            for k in ("threads", "rss_kb", "pss_kb", "fds", "cpu"):
                agg[k] += s[k]
        else:
            agg["others"] += 1
            agg["others_rss_kb"] += s["rss_kb"]
            agg["others_pss_kb"] += s["pss_kb"]
    agg["system_procs"] = sum(1 for p in os.listdir("/proc") if p.isdigit())
    return agg


class ProcEvents:
    """Counts processes created and programs exec'd on the host, from the kernel's proc connector (needs
    root). /proc/stat's `processes` counts every clone, threads included, which charges a Go client's runtime
    threads as processes."""

    def __init__(self):
        self.procs = self.execs = 0
        self.lock = threading.Lock()
        self.sock = socket.socket(socket.AF_NETLINK, socket.SOCK_DGRAM, 11)  # NETLINK_CONNECTOR
        self.sock.setsockopt(socket.SOL_SOCKET, 33, 16 << 20)  # SO_RCVBUFFORCE: a burst must not overrun it
        self.lost = 0
        self.sock.bind((os.getpid(), 1))  # CN_IDX_PROC
        cn = struct.pack("=IIIIHH", 1, 1, 0, 0, 4, 0) + struct.pack("=I", 1)  # PROC_CN_MCAST_LISTEN
        self.sock.send(struct.pack("=IHHII", 16 + len(cn), 3, 0, 0, os.getpid()) + cn)
        threading.Thread(target=self.read, daemon=True).start()

    def read(self):
        while True:
            try:
                data = self.sock.recv(4096)
            except OSError:  # ENOBUFS: events were dropped
                self.lost += 1
                continue
            what = struct.unpack_from("=I", data, 36)[0]
            with self.lock:
                if what == 1:  # PROC_EVENT_FORK: a new process, not a thread, has child_pid == child_tgid
                    child_pid, child_tgid = struct.unpack_from("=II", data, 60)
                    self.procs += child_pid == child_tgid
                elif what == 2:  # PROC_EVENT_EXEC
                    self.execs += 1

    def counts(self):
        time.sleep(0.05)  # let events already sent be read
        with self.lock:
            return self.procs, self.execs


EVENTS = None


def forks():
    return EVENTS.counts()[0]


def execs():
    return EVENTS.counts()[1]


def host_cpu():
    with open("/proc/stat") as f:
        v = [int(x) for x in f.readline().split()[1:]]
    idle = v[3] + v[4]
    return sum(v), idle


def window(impl, seconds):
    """Daemon CPU and host CPU over `seconds`, with list/screen latency probed during it."""
    a, (t_a, i_a), t0, f0 = snapshot(impl), host_cpu(), time.time(), forks()
    lists, screens = [], []
    while time.time() - t0 < seconds:
        lists.append(impl.zmx_cli("list")[0])
        screens.append(impl.zmx_cli("screen", "s0")[0])
        time.sleep(max(0, seconds / 8 - (time.time() - t0) % (seconds / 8)))
    b, (t_b, i_b) = snapshot(impl), host_cpu()
    el = time.time() - t0
    probes = 2 * len(lists)
    with open("/proc/loadavg") as f:
        load1 = float(f.read().split()[0])
    snap = dict(b)
    snap.update({
        "daemon_cpu_pct": 100 * (b["cpu"] - a["cpu"]) / el,
        "host_busy_pct": 100 * (1 - (i_b - i_a) / max(1, t_b - t_a)),
        "loadavg1": load1,
        "forks_per_probe": (forks() - f0) / max(1, probes),
        "list_s": dist(lists),
        "screen_s": dist(screens),
    })
    return snap


def gone(impl, timeout=60):
    t0 = time.time()
    while time.time() - t0 < timeout:
        if not procs_of(impl.zdir, impl.daemon_exe):
            return time.time() - t0
        time.sleep(0.05)
    return None


def settle(limit=0.3, timeout=240):
    """Wait for the 1-minute loadavg to fall, so one side's load is not charged to the other."""
    end = time.time() + timeout
    while time.time() < end:
        with open("/proc/loadavg") as f:
            if float(f.read().split()[0]) < limit:
                return
        time.sleep(2)


def fresh_dir(base, kind):
    zdir = os.path.join(base, kind)
    shutil.rmtree(zdir, ignore_errors=True)
    os.makedirs(os.path.join(zdir, "m"), mode=0o700)
    return zdir


def run_impl(kind, args):
    base = "/tmp/agmux-bench-%d" % os.getpid()
    impl = Impl(kind, args.zmx, args.agmux, fresh_dir(base, kind))
    names = ["s%d" % i for i in range(args.n)]
    res = {"impl": kind}

    creates, execs = [], []
    f0 = forks()
    for n in names:
        t0, t1, marker = impl.create(n)
        e = exec_time(marker)
        creates.append(t1 - t0)
        execs.append(e - t0 if e else float("nan"))
    res["start"] = {"create_s": dist(creates), "exec_s": dist([x for x in execs if x == x]),
                    "first_create_s": creates[0], "first_exec_s": execs[0], "forks": forks() - f0}
    time.sleep(3)
    res["idle"] = window(impl, args.idle_seconds)

    open(os.path.join(impl.zdir, "go"), "w").close()
    time.sleep(3)
    res["load"] = window(impl, args.load_seconds)

    t0, f0 = time.time(), forks()
    impl.zmx_cli("kill", *names, "--force")
    res["teardown"] = {"kill_cmd_s": time.time() - t0, "all_gone_s": gone(impl), "forks": forks() - f0}

    impl = Impl(kind, args.zmx, args.agmux, fresh_dir(base, kind))
    t0, f0 = time.time(), forks()
    with ThreadPoolExecutor(args.burst_workers) as ex:
        markers = list(ex.map(lambda n: impl.create(n)[2], names))
    t_created = time.time() - t0
    last = max(exec_time(m) or float("inf") for m in markers)
    res["burst"] = {"workers": args.burst_workers, "all_created_s": t_created, "all_exec_s": last - t0,
                    "forks": forks() - f0,
                    "snapshot": snapshot(impl)}
    impl.zmx_cli("kill", *names, "--force")
    gone(impl)
    shutil.rmtree(base, ignore_errors=True)
    return res


def fmt(v, unit=""):
    if v is None:
        return "—"
    if isinstance(v, float):
        return ("%.1f" % v if abs(v) >= 10 else "%.3g" % v) + unit
    return "%s%s" % (v, unit)


def ms(d, k="p50"):
    return fmt(d[k] * 1000 if d and d.get(k) is not None else None, " ms")


def report(n, results, versions):
    z, a = results["zmx"], results["agmux"]
    rows = [("**start**", "", "")]
    for k, label in (("create_s", "create command"), ("exec_s", "create → program exec")):
        for p in ("p50", "p95", "max"):
            rows.append(("%s %s" % (label, p), ms(z["start"][k], p), ms(a["start"][k], p)))
    rows.append(("first create (agmux: spawns the daemon)", fmt(z["start"]["first_create_s"] * 1000, " ms"),
                 fmt(a["start"]["first_create_s"] * 1000, " ms")))
    rows.append(("processes spawned by %d sequential creates" % n, fmt(z["start"]["forks"]), fmt(a["start"]["forks"])))
    rows.append(("processes spawned by the burst", fmt(z["burst"]["forks"]), fmt(a["burst"]["forks"])))
    rows.append(("burst: %d creates, %d workers, until all exec'd" % (n, z["burst"]["workers"]),
                 fmt(z["burst"]["all_exec_s"], " s"), fmt(a["burst"]["all_exec_s"], " s")))
    for phase in ("idle", "load"):
        zp, ap = z[phase], a[phase]
        rows.append(("**%s**" % phase, "", ""))
        rows += [
            ("daemon processes", fmt(zp["daemons"]), fmt(ap["daemons"])),
            ("other processes (programs)", fmt(zp["others"]), fmt(ap["others"])),
            ("processes on the host", fmt(zp["system_procs"]), fmt(ap["system_procs"])),
            ("daemon threads", fmt(zp["threads"]), fmt(ap["threads"])),
            ("daemon fds", fmt(zp["fds"]), fmt(ap["fds"])),
            ("daemon RSS (sum)", fmt(zp["rss_kb"] / 1024, " MiB"), fmt(ap["rss_kb"] / 1024, " MiB")),
            ("daemon PSS (sum)", fmt(zp["pss_kb"] / 1024, " MiB"), fmt(ap["pss_kb"] / 1024, " MiB")),
            ("daemon CPU (% of one core)", fmt(zp["daemon_cpu_pct"], "%"), fmt(ap["daemon_cpu_pct"], "%")),
            ("host CPU busy (all cores)", fmt(zp["host_busy_pct"], "%"), fmt(ap["host_busy_pct"], "%")),
            ("loadavg 1m at end", fmt(zp["loadavg1"]), fmt(ap["loadavg1"])),
            ("processes spawned per list/screen probe", fmt(zp["forks_per_probe"]), fmt(ap["forks_per_probe"])),
            ("`zmx list` p50 / max", ms(zp["list_s"]) + " / " + ms(zp["list_s"], "max"),
             ms(ap["list_s"]) + " / " + ms(ap["list_s"], "max")),
            ("`zmx screen` p50 / max", ms(zp["screen_s"]) + " / " + ms(zp["screen_s"], "max"),
             ms(ap["screen_s"]) + " / " + ms(ap["screen_s"], "max")),
        ]
    rows.append(("**teardown**", "", ""))
    rows.append(("`zmx kill` of all", fmt(z["teardown"]["kill_cmd_s"], " s"), fmt(a["teardown"]["kill_cmd_s"], " s")))
    rows.append(("until every process is gone", fmt(z["teardown"]["all_gone_s"], " s"),
                 fmt(a["teardown"]["all_gone_s"], " s")))
    rows.append(("processes spawned by the kill", fmt(z["teardown"]["forks"]), fmt(a["teardown"]["forks"])))
    out = ["## N = %d sessions" % n, "", versions, "", "| metric | zmx | agmux |", "|---|---|---|"]
    out += ["| %s | %s | %s |" % r for r in rows]
    return "\n".join(out) + "\n"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("zmx")
    ap.add_argument("agmux")
    ap.add_argument("n", type=int)
    ap.add_argument("out")
    ap.add_argument("--idle-seconds", type=float, default=10)
    ap.add_argument("--load-seconds", type=float, default=15)
    ap.add_argument("--burst-workers", type=int, default=16)
    args = ap.parse_args()
    args.zmx, args.agmux = os.path.realpath(args.zmx), os.path.realpath(args.agmux)
    global EVENTS
    EVENTS = ProcEvents()
    os.makedirs(args.out, exist_ok=True)
    results = {}
    for kind in ("zmx", "agmux"):
        settle()
        print("== %s, N=%d" % (kind, args.n), file=sys.stderr, flush=True)
        results[kind] = run_impl(kind, args)
    zv = subprocess.run([args.zmx, "version"], capture_output=True, text=True).stdout.split("\n")[0]
    av = subprocess.run([args.agmux, "version"], capture_output=True, text=True).stdout.strip()
    with open("/proc/cpuinfo") as f:
        cpu = next((l.split(":", 1)[1].strip() for l in f if l.startswith("model name")), "?")
    versions = "%s; %s; host: %d cores (%s), %d MiB" % (
        " ".join(zv.split()), av, os.cpu_count(), cpu,
        os.sysconf("SC_PAGE_SIZE") * os.sysconf("SC_PHYS_PAGES") // 2**20)
    if EVENTS.lost:
        versions += "; WARNING: the proc connector overran %d times, spawn counts are low" % EVENTS.lost
    with open(os.path.join(args.out, "bench-%d.json" % args.n), "w") as f:
        json.dump({"n": args.n, "versions": versions, "results": results}, f, indent=1)
    md = report(args.n, results, versions)
    with open(os.path.join(args.out, "bench-%d.md" % args.n), "w") as f:
        f.write(md)
    print(md)


main()
