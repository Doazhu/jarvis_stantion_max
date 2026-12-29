import os
import struct
import sys
import time
from pathlib import Path


def frame(size, value):
    sys.stdout.buffer.write(struct.pack(">II", size, value) + b"\1" * size)
    sys.stdout.buffer.flush()


pid = os.getpid()
status = Path("proc/status")
frame(0, pid)
for line in sys.stdin.buffer:
    code = int(line)
    if code == 1:
        Path("busy").touch()
        deadline = time.monotonic() + 5
        while not Path("release").exists() and time.monotonic() < deadline:
            time.sleep(0.01)
    if code == 2:
        Path("unexpected").touch()
    if code == 3:
        status.write_text("State: Z\n")
        time.sleep(0.5)
        sys.exit(1)
    if code == 4:
        sys.exit(1)
    frame(441000 if code == 5 else 4410, 0)
    frame(0, 25000)
