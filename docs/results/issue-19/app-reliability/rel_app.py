#!/usr/bin/env python3
"""rel_app.py SIDE ROOT: the Mac agterm app (a Debug instance in Live mode) over one session host; rel.py's steps,
with the app's quit and relaunch for the restart. AGTERM_ZMX_PATH is ROOT/srv-SIDE/zmx.

ROOT holds srv-SIDE (the server package; on the agmux side zmx is zmxshim, with real/zmx and agmux/zmx beside it).
Writes ROOT/rel-SIDE.json and ROOT/rel-SIDE.log.
"""
import concurrent.futures as cf, json, os, re, signal, subprocess, sys, time

side, root = sys.argv[1], sys.argv[2]
SEQ, BURST, LOAD, LOAD_S = (int(x) for x in (sys.argv[3:7] or [60, 30, 30, 60]))
pkg = f"{root}/srv-{side}"
APP = "/Users/andrijh_u/src/agterm/agterm-win/.claude/worktrees/mac-run/build/DerivedData/Build/Products/Debug/agterm.app"
ctl = f"{APP}/Contents/MacOS/agtermctl"
daemon_exe = os.path.realpath(f"{pkg}/agmux/zmx" if side == "agmux" else f"{pkg}/zmx")
env = {k: v for k, v in os.environ.items() if not k.startswith(("AGTERM_", "ZMX_", "GHOSTTY_", "CLAUDE"))}
env.update(AGTERM_STATE_DIR=f"{root}/state-{side}")
logf = open(f"{root}/rel-{side}.log", "w")
R = {"side": side}
UUID = re.compile(r"^[0-9A-F-]{36}$")


def log(m):
    line = time.strftime("%H:%M:%S ") + m
    print(line, flush=True)
    logf.write(line + "\n")
    logf.flush()


def run(*a, timeout=60):
    try:
        p = subprocess.run([ctl, *a], env=env, capture_output=True, text=True, timeout=timeout)
        return (p.stdout + p.stderr).strip()
    except subprocess.TimeoutExpired:
        return "timeout"


def ms(t0):
    return round((time.monotonic() - t0) * 1000)


def pct(xs, p):
    if not xs:
        return None
    s = sorted(xs)
    return s[min(len(s) - 1, int(len(s) * p))]


app_pid = None


def find_app():
    out = subprocess.run(["ps", "-axww", "-E", "-o", "pid=,command="], capture_output=True, text=True).stdout
    for line in out.splitlines():
        pid, cmd = line.split(None, 1)
        if cmd.startswith(f"{APP}/Contents/MacOS/agterm ") and f"AGTERM_STATE_DIR={env['AGTERM_STATE_DIR']} " in cmd:
            return int(pid)
    return None


def start_server():
    global app_pid
    st = env["AGTERM_STATE_DIR"]
    os.makedirs(f"{st}/windows", exist_ok=True)
    if not os.path.exists(f"{st}/settings.json"):
        open(f"{st}/settings.json", "w").write('{"restoreMode":"live"}')
    t0 = time.monotonic()
    subprocess.run(["open", "-n", "--env", f"AGTERM_STATE_DIR={st}", "--env", f"AGTERM_ZMX_PATH={pkg}/zmx", APP], env=env, check=True)
    while time.monotonic() - t0 < 60:
        if '"ok":true' in run("tree", "--json", timeout=10):
            app_pid = find_app()
            return ms(t0)
        time.sleep(0.25)
    raise SystemExit(f"app {side} did not answer in 60 s")


def stop_server():
    if app_pid:
        os.kill(app_pid, signal.SIGTERM)
        for _ in range(150):
            try:
                os.kill(app_pid, 0)
            except OSError:
                return
            time.sleep(0.1)
        log(f"app {app_pid} did not exit on SIGTERM")


def new_session():
    o = run("session", "new")
    if UUID.match(o):
        return o
    log(f"new failed: {o}")
    return None


def probe(sid, tag, timeout_ms=15000):
    """Types a marker and waits for its output (the echoed line shows $((1+1)), the output 2); ms or -1."""
    t0 = time.monotonic()
    r = run("session", "type", "--target", sid, f"echo MK-$((1+1))-{tag}\r")
    if "ok" not in r:
        log(f"type {sid} failed: {r}")
        return -1
    pat = re.compile(rf"MK-2-{tag}(\s|$)")
    while ms(t0) < timeout_ms:
        if pat.search(run("session", "text", "--target", sid, "--lines", "60")):
            return ms(t0)
        time.sleep(0.1)
    log(f"probe {sid} {tag} timed out: {run('session', 'text', '--target', sid, '--lines', '5')!r}")
    return -1


def close(sid):
    r = run("session", "close", "--target", sid)
    if "ok" not in r:
        log(f"close {sid} failed: {r}")
        return False
    return True


def procs_darwin():
    out = {}
    for line in subprocess.run(["ps", "-axww", "-o", "pid=,ppid=,rss=,comm="], capture_output=True, text=True).stdout.splitlines():
        pid, ppid, rss, exe = line.split(None, 3)
        exe = os.path.realpath(exe) if exe.startswith("/") else exe
        out[int(pid)] = dict(ppid=int(ppid), name=os.path.basename(exe), exe=exe, rss=int(rss), threads=None)
    return out


def threads_darwin(pid):
    r = subprocess.run(["ps", "-M", "-p", str(pid)], capture_output=True, text=True).stdout.splitlines()
    return max(0, len(r) - 1)


def procs():
    if sys.platform == "darwin":
        return procs_darwin()
    out = {}
    for d in os.listdir("/proc"):
        if not d.isdigit():
            continue
        try:
            st = open(f"/proc/{d}/stat").read()
            ppid = int(st[st.rindex(")") + 2:].split()[1])
            name = st[st.index("(") + 1:st.rindex(")")]
            try:
                exe = os.readlink(f"/proc/{d}/exe")
            except OSError:
                exe = ""
            status = open(f"/proc/{d}/status").read()
            rss = int(re.search(r"VmRSS:\s+(\d+)", status).group(1)) if "VmRSS" in status else 0
            thr = int(re.search(r"Threads:\s+(\d+)", status).group(1))
            out[int(d)] = dict(ppid=ppid, name=name, exe=exe, rss=rss, threads=thr)
        except (OSError, ValueError, AttributeError):
            pass
    return out


def host_procs():
    """This side's daemons (the session-host executable) and everything under them."""
    ps = procs()
    # a daemon runs a program; a pane's `zmx attach` client of the same binary only has the daemon it forked
    daemons = [p for p, i in ps.items() if i["exe"] == daemon_exe
               and any(c["ppid"] == p and c["exe"] != daemon_exe for c in ps.values())]
    ids = set(daemons)
    while True:
        more = {p for p, i in ps.items() if i["ppid"] in ids} - ids
        if not more:
            break
        ids |= more
    names = {}
    for p in ids:
        names[ps[p]["name"]] = names.get(ps[p]["name"], 0) + 1
    return dict(daemons=len(daemons), processes=len(ids), byName=", ".join(f"{k} {v}" for k, v in sorted(names.items())),
                daemonThreads=sum(ps[p]["threads"] if ps[p]["threads"] is not None else threads_darwin(p) for p in daemons),
                daemonRssMiB=round(sum(ps[p]["rss"] for p in daemons) / 1024, 1),
                allRssMiB=round(sum(ps[p]["rss"] for p in ids) / 1024, 1))


def kill_leftovers():
    for p, i in procs().items():
        if i["exe"].startswith(os.path.realpath(pkg) + "/"):
            try:
                os.kill(p, signal.SIGKILL)
            except OSError:
                pass


def hosts():
    out = subprocess.run(["ps", "-axww", "-o", "pid=,command="], capture_output=True, text=True).stdout
    return {int(l.split()[0]): l.split()[3] for l in out.splitlines() if f"{APP}/Contents/MacOS/agterm-session-host host " in l}


hosts_before = set(hosts())
kill_leftovers()
subprocess.run(["rm", "-rf", env["AGTERM_STATE_DIR"]])
R["serverStartMs"] = start_server()
time.sleep(3)
base = host_procs()  # the session the launch window opens
R["baseline"] = base
log(f"app {side} up pid {app_pid} in {R['serverStartMs']} ms, baseline {base['processes']} processes")

# 1. seq
lat, new_ms, fail = [], [], 0
for i in range(SEQ):
    t0 = time.monotonic()
    sid = new_session()
    new_ms.append(ms(t0))
    if not sid:
        fail += 1
        continue
    if probe(sid, f"s{i}") < 0:
        fail += 1
    else:
        lat.append(ms(t0))
    if not close(sid):
        fail += 1
time.sleep(10)
R["seq"] = dict(cycles=SEQ, failed=fail, newP50=pct(new_ms, .5), newMax=max(new_ms), firstOutputP50=pct(lat, .5),
                firstOutputP95=pct(lat, .95), firstOutputMax=max(lat, default=None), leftAfterClose=host_procs())
log("seq: " + json.dumps(R["seq"]))

# 2. burst
pool = cf.ThreadPoolExecutor(16)
t0 = time.monotonic()
ids = list(pool.map(lambda _: run("session", "new"), range(BURST)))
burst_ms = ms(t0)
good = [i for i in ids if UUID.match(i)]
for i in ids:
    if not UUID.match(i):
        log(f"burst new failed: {i}")
dead = sum(probe(s, f"b{n}") < 0 for n, s in enumerate(good))
R["burst"] = dict(creates=BURST, createFailed=BURST - len(good), allCreatedMs=burst_ms, unresponsive=dead, hosts=host_procs())
R["burst"]["closeFailed"] = sum(not ok for ok in pool.map(close, good))
time.sleep(10)
R["burst"]["leftAfterClose"] = host_procs()
log("burst: " + json.dumps(R["burst"]))

# 3. load
ids = [s for s in (new_session() for _ in range(LOAD)) if s]
for n, s in enumerate(ids):
    probe(s, f"l{n}")
R["idle"] = host_procs()
load_line = (f"end=$((SECONDS+{LOAD_S})); i=0; while [ $SECONDS -lt $end ]; do i=$((i+1)); "
             "echo \"load line $i padding padding padding\"; done\r")
for s in ids:
    run("session", "type", "--target", s, load_line)
reads, read_fail, under = [], 0, None
t0 = time.monotonic()
while time.monotonic() - t0 < LOAD_S:
    for s in ids:
        t1 = time.monotonic()
        t = run("session", "text", "--target", s, "--lines", "5")
        reads.append(ms(t1))
        read_fail += "load line" not in t
    if under is None and time.monotonic() - t0 > LOAD_S / 2:
        under = host_procs()
time.sleep(5)
dead = sum(probe(s, f"a{n}", 30000) < 0 for n, s in enumerate(ids))
R["load"] = dict(sessions=len(ids), seconds=LOAD_S, textReads=len(reads), textReadsWithoutOutput=read_fail,
                 textP50=pct(reads, .5), textP95=pct(reads, .95), textMax=max(reads, default=None),
                 unresponsiveAfter=dead, underLoad=under)
log("load: " + json.dumps(R["load"]))

# 4. restart
before = host_procs()
stop_server()
time.sleep(3)
down = host_procs()
up = start_server()
tree = run("tree", "--json")
found = sum(s in tree for s in ids)
t0 = time.monotonic()
dead = sum(probe(s, f"r{n}", 30000) < 0 for n, s in enumerate(ids))
R["restart"] = dict(sessions=len(ids), daemonsBefore=before["daemons"], processesBefore=before["processes"],
                    daemonsWhileDown=down["daemons"], processesWhileDown=down["processes"], serverUpMs=up,
                    inTreeAfter=found, unresponsiveAfter=dead, allAnsweredMs=ms(t0), after=host_procs())
log("restart: " + json.dumps(R["restart"]))

# 5. cleanup
t0 = time.monotonic()
close_fail = sum(not ok for ok in pool.map(close, ids))
close_ms, gone = ms(t0), None
while time.monotonic() - t0 < 30:
    if host_procs()["processes"] <= base["processes"]:
        gone = ms(t0)
        break
    time.sleep(0.2)
R["cleanup"] = dict(closeFailed=close_fail, closeAllMs=close_ms, allGoneMs=gone, left=host_procs())
log("cleanup: " + json.dumps(R["cleanup"]))

stop_server()
kill_leftovers()
for pid, d in hosts().items():
    if pid not in hosts_before:
        subprocess.run([f"{APP}/Contents/MacOS/agterm-session-host", "stop", d], capture_output=True, timeout=20)
        try:
            os.kill(pid, signal.SIGTERM)
        except OSError:
            pass
json.dump(R, open(f"{root}/rel-{side}.json", "w"), indent=1)
log(f"done {side}")
