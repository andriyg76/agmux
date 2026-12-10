"""Runs a command under a pty and plays steps into it; writes everything the pty printed to OUT.

usage: ptydrive.py STEPS -- argv...
STEPS is ';'-separated: w:<text> (\\r is Enter), s:<seconds>, z:<rows>x<cols> (resize + SIGWINCH), d (Ctrl-\\).
Prints the child's exit code.
"""
import fcntl, os, pty, select, signal, struct, sys, termios, time

i = sys.argv.index("--")
steps, argv = sys.argv[1].split(";"), sys.argv[i + 1:]
pid, fd = pty.fork()
if pid == 0:
    os.execvp(argv[0], argv)


def setsize(r, c):
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", r, c, 0, 0))


out = b""


def pump(t):
    global out
    end = time.time() + t
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.05)
        if r:
            try:
                out += os.read(fd, 65536)
            except OSError:
                return


setsize(30, 100)
pump(0.8)
for st in filter(None, steps):
    if st.startswith("w:"):
        os.write(fd, st[2:].replace("\\r", "\r").encode())
        pump(0.6)
    elif st.startswith("s:"):
        pump(float(st[2:]))
    elif st.startswith("z:"):
        r, c = map(int, st[2:].split("x"))
        setsize(r, c)
        os.kill(pid, signal.SIGWINCH)
        pump(0.5)
    elif st == "d":
        os.write(fd, b"\x1c")
        pump(0.8)
deadline = time.time() + 5
while time.time() < deadline:
    done, status = os.waitpid(pid, os.WNOHANG)
    if done:
        break
    pump(0.1)
else:
    os.kill(pid, signal.SIGKILL)
    _, status = os.waitpid(pid, 0)
open(os.environ.get("OUT", "/dev/null"), "wb").write(out)
print(os.waitstatus_to_exitcode(status))
