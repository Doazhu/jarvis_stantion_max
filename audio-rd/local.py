"""Private workstation only. No network and no access to station storage."""

import argparse
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import wave

from cascade import Cascade, Config, TriggerWindow

ROOT = Path.home() / ".jarvis-cascade"
LIMIT, BYTES, TTL = 30, 2 * 1024 * 1024, 86400


def private(path):
    path.mkdir(mode=0o700, exist_ok=True)
    if (
        path.is_symlink()
        or path.stat().st_uid != os.getuid()
        or path.stat().st_mode & 0o777 != 0o700
        or any((p / ".git").exists() for p in [path, *path.parents])
    ):
        raise PermissionError("need private directory outside Git")
    return path


def clips():
    private(ROOT)
    for name in ("positive", "negative"):
        for p in private(ROOT / name).glob("*.wav"):
            if p.is_symlink() or not p.is_file() or p.stat().st_mode & 0o077:
                raise PermissionError("unsafe file")
            yield p


def clean(purge=False):
    for p in list(clips()):
        if purge or time.time() - p.stat().st_mtime >= TTL:
            p.unlink()
            p.with_suffix(".json").unlink(missing_ok=True)


def save(group, pcm):
    """Explicit collector only. 1.5–2s, e.g. 1.2s before and 0.6s after."""
    if (
        group not in ("positive", "negative")
        or not 48000 <= len(pcm) <= 64000
        or len(pcm) % 2
    ):
        raise ValueError("invalid clip")
    with (private(ROOT) / ".lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        clean()
        files = list(clips())
        if (
            len(files) >= LIMIT
            or sum(p.stat().st_size for p in files) + 44 + len(pcm) > BYTES
        ):
            raise BufferError("collection full")
        with tempfile.NamedTemporaryFile(
            dir=ROOT / group, suffix=".wav", delete=False
        ) as f:
            with wave.open(f, "wb") as w:
                w.setparams((1, 2, 16000, 0, "NONE", ""))
                w.writeframes(pcm)


class Collector:
    """Future detector adapter. Feed PCM before signalling a raw trigger."""

    def __init__(self, group, *, opt_in=False):
        self.group = group
        self.window = TriggerWindow(opt_in=opt_in)
        if opt_in:
            private(ROOT)
            self.expires = time.monotonic() + TTL

    def feed(self, pcm, *, trigger=False):
        clip = self.window.feed(pcm)
        if clip and time.monotonic() < self.expires:
            start_expiry()
            save(self.group, clip)
        if trigger:
            self.window.trigger()


def start_expiry():
    subprocess.Popen(
        [sys.executable, __file__, "expire"],
        start_new_session=True,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )


def collect(group, count):
    import sounddevice as sd

    start_expiry()
    for i in range(count):
        input(f"{i+1}/{count} Enter — произнесите фразу за 1,8 с ")
        with sd.RawInputStream(samplerate=16000, channels=1, dtype="int16") as mic:
            pcm, overflow = mic.read(28800)
        if overflow:
            raise BufferError("capture overflow")
        save(group, bytes(pcm))


def curve():
    # Scores from a separate, local replay of the detector, never from VAD.
    rows = []
    for p in clips():
        with wave.open(str(p)) as w:
            seconds = w.getnframes() / w.getframerate()
        frames = json.loads(p.with_suffix(".json").read_text())
        if not frames or any(not 0 <= t < seconds * 1000 for t, s in frames):
            raise ValueError("need aligned detector frames")
        rows.append((p.parent.name == "positive", seconds, frames))
    positives = sum(pos for pos, _, _ in rows)
    hours = sum(sec for pos, sec, _ in rows if not pos) / 3600
    if not hours or not positives:
        raise ValueError("both groups required")
    for threshold in (0.97, 0.985, 0.995, 0.999):
        for k in (2, 3, 4):
            fp = misses = 0
            for pos, _, frames in rows:
                gate = Cascade(
                    Config(
                        enabled=True,
                        threshold=threshold,
                        playback=max(0.995, threshold),
                        k=k,
                    )
                )
                hits = 0
                for t, s in frames:
                    if gate.frame(t, s) == "listen":
                        hits += 1
                        gate.finish(t)
                misses += int(pos and not hits)
                if not pos:
                    fp += hits
            yield dict(
                threshold=threshold,
                k=k,
                negative_hours=hours,
                positives=positives,
                FAR=fp / hours,
                FRR=misses / positives,
            )


def hard_config():
    """Explicit offline opt-in only. Never changes the stock model."""
    path = private(ROOT) / "hard.json"
    if path.is_symlink():
        raise PermissionError
    data = json.loads(path.read_text())
    return Config(
        enabled=True,
        threshold=data["threshold"],
        k=data["k"],
        playback=data["playback"],
    )


def profile(values):
    current, backup = ROOT / "hard.json", ROOT / "hard.bak"
    if current.is_symlink() or backup.is_symlink():
        raise PermissionError
    if values is None:
        backup.replace(current)
        return
    threshold, k = values
    Config(threshold=threshold, playback=max(0.995, threshold), k=k)
    with tempfile.NamedTemporaryFile(dir=ROOT, mode="w", delete=False) as tmp:
        json.dump(dict(threshold=threshold, k=k, playback=max(0.995, threshold)), tmp)
    if current.exists():
        os.replace(current, backup)
    os.replace(tmp.name, current)


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    cmd = parser.add_subparsers(dest="action", required=True)
    capture = cmd.add_parser("collect")
    capture.add_argument("--opt-in", action="store_true", required=True)
    capture.add_argument("group", choices=["positive", "negative"])
    capture.add_argument("count", type=int, choices=range(1, LIMIT + 1))
    tune = cmd.add_parser("profile")
    tune.add_argument("threshold", type=float)
    tune.add_argument("k", type=int, choices=range(1, 5))
    for name in ("rollback", "curve", "purge", "expire"):
        cmd.add_parser(name)
    args = parser.parse_args()
    clean(args.action == "purge")
    if args.action == "expire":
        # Also cover the interval before the first manual trigger.
        with (ROOT / ".expiry").open("a") as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                sys.exit(0)
            while True:
                time.sleep(60)
                clean()
                if not list(clips()) and not (ROOT / ".collecting").exists():
                    break
    elif args.action == "collect":
        marker = ROOT / ".collecting"
        marker.touch()
        try:
            collect(args.group, args.count)
        finally:
            marker.unlink(missing_ok=True)
    elif args.action == "curve":
        for row in curve():
            print(json.dumps(row))
    elif args.action in ("rollback", "profile"):
        profile(None if args.action == "rollback" else (args.threshold, args.k))
