"""Offline adapter. One instance per mono stream, monotonic timestamps in ms."""

from collections import deque
from dataclasses import dataclass
from math import isfinite


@dataclass(frozen=True)
class Config:
    enabled: bool = False
    threshold: float = 0.97
    playback: float = 0.995
    tts_guard_ms: int = 450
    k: int = 3
    n: int = 4
    min_ms: int = 100
    cooldown_ms: int = 1500
    max_gap_ms: int = 80
    timeout_ms: int = 1200
    command_ms: int = 8000
    speaker_rd: bool = False

    def __post_init__(self):
        if not (
            1 <= self.k <= self.n <= 64
            and 0 <= self.threshold <= self.playback <= 1
            and min(self.min_ms, self.cooldown_ms, self.tts_guard_ms) >= 0
            and self.command_ms >= self.timeout_ms
            and min(self.max_gap_ms, self.timeout_ms) > 0
        ):
            raise ValueError("invalid cascade parameters")


class Cascade:
    def __init__(self, cfg=Config(), vad=None):
        self.cfg, self.vad = cfg, vad
        self.frames = deque(maxlen=cfg.n)
        self.until = self.last = -1
        self.pending = self.mode = None
        self.count = dict.fromkeys(
            (
                "wake_total",
                "rejected_debounce",
                "rejected_vad",
                "rejected_tts_guard",
                "silent_drop",
                "interrupted_reply",
            ),
            0,
        )
        self.hist = [0] * 4

    def snapshot(self):
        c = self.cfg
        return dict(
            version=1,
            enabled=c.enabled,
            tts_guard_ms=c.tts_guard_ms,
            k=c.k,
            n=c.n,
            score=dict(edges=[0.97, 0.99, 0.995], bins=self.hist.copy()),
            **self.count
        )

    def frame(
        self,
        ms,
        score,
        *,
        tts_start=None,
        music=False,
        pcm=b"",
        owner=False,
        speech_ms=0
    ):
        """Return pass (legacy), reject, or listen. No cancel before finish."""
        c = self.cfg
        if not c.enabled:
            return "pass"
        if ms <= self.last or not isfinite(score) or not 0 <= score <= 1:
            raise ValueError("invalid frame")
        mode = (tts_start, music, owner if c.speaker_rd else False)
        if mode != self.mode or ms - self.last > c.max_gap_ms:
            self.frames.clear()
        self.mode, self.last = mode, ms
        if self.pending:
            if ms >= self.deadline:
                return self.finish(ms)
            if speech_ms >= 160:
                self.deadline = self.pending[0] + c.command_ms
            return "pending"
        active = tts_start is not None
        if score >= c.threshold:
            self.count["wake_total"] += 1
            self.hist[sum(score >= edge for edge in (0.97, 0.99, 0.995))] += 1
        guarded = active and ms - tts_start < c.tts_guard_ms
        high = active or music or (c.speaker_rd and not owner)
        good = score >= (c.playback if high else c.threshold)
        if guarded or ms < self.until:
            self.frames.clear()
        else:
            self.frames.append((ms, good))
        if score < c.threshold:
            return "reject"
        run = []
        for stamp, ok in reversed(self.frames):
            if not ok:
                break
            run.append(stamp)
        if len(run) < c.k or ms - run[-1] < c.min_ms:
            self.count["rejected_tts_guard" if guarded else "rejected_debounce"] += 1
            return "reject"
        self.frames.clear()
        self.until = ms + c.cooldown_ms
        if self.vad and not self.vad(pcm):
            self.count["rejected_vad"] += 1
            return "reject"
        self.deadline = ms + c.timeout_ms
        self.pending = (ms, score, active, owner)
        return "listen"

    def finish(self, ms, *, coherent=False, speech_ms=0, interrupted=False):
        start, score, active, owner = self.pending
        if ms < start:
            raise ValueError("clock moved backwards")
        self.pending = None
        ok = coherent and speech_ms >= 160 and ms < self.deadline
        reason = "accept" if ok else "silent_drop"
        if not ok:
            self.count[reason] += 1
        elif active and interrupted:
            self.count["interrupted_reply"] += 1
        policy = "guest" if self.cfg.speaker_rd and not owner else "normal"
        return (
            policy if ok else "resume",
            dict(
                reason=reason,
                score=score,
                vad_ok=True if self.vad else None,
                tts_active=active,
                ms=ms - start,
            ),
        )


class TriggerWindow:
    """Opt-in PCM16 ring. Call trigger between feed blocks, store only on completion."""

    def __init__(self, *, opt_in=False):
        self.ring = bytearray() if opt_in else None
        self.left = 0

    def trigger(self):
        if self.ring is not None and len(self.ring) == 38400 and not self.left:
            self.left = 19200

    def feed(self, block):
        if self.ring is None:
            return None
        if len(block) > 64000 or len(block) % 2:
            raise ValueError("invalid PCM block")
        result = None
        if self.left:
            size = min(self.left, len(block))
            self.ring.extend(block[:size])
            self.left -= size
            if self.left:
                return None
            result = bytes(self.ring)
            block = block[size:]
        self.ring.extend(block)
        del self.ring[:-38400]
        return result
