import json
import os
import time
import pytest
import numpy as np
import local
from cascade import Cascade, Config, TriggerWindow
from speaker import match


def gate(**kwargs):
    return Cascade(Config(enabled=True, **kwargs))


def test_bypass_and_speaker():
    assert Cascade().frame(93, 0.999, tts_start=0) == "pass"
    assert not match(None, None, None, threshold=0.9)
    for owner in (False, True):
        g = gate(speaker_rd=True)
        for t in (0, 50, 100):
            result = g.frame(t, 1, owner=owner)
        assert result == "listen"
        action, _ = g.finish(450, coherent=True, speech_ms=320)
        assert action == ("normal" if owner else "guest")


def test_echo_barge_cooldown():
    g = gate()
    for t in (0, 50, 93, 449, 450, 500):
        assert g.frame(t, 0.999, tts_start=0) == "reject"
    assert g.frame(550, 0.999, tts_start=0) == "listen"
    g.finish(800, coherent=True, speech_ms=220, interrupted=True)
    for t in (850, 900, 950):
        assert g.frame(t, 1) == "reject"
    s = g.snapshot()
    assert s["interrupted_reply"] == 1 and s["rejected_tts_guard"] == 4
    assert sum(s["score"]["bins"]) == s["wake_total"] == 10
    assert json.loads(json.dumps(s)) == s


@pytest.mark.parametrize("scores", [[1], [1, 1], [1, 0, 1, 1], [0.5] * 20])
def test_impulses(scores):
    g = gate()
    for i, s in enumerate(scores):
        assert g.frame(i * 50, s) == "reject"


def test_quiet_music_drop_timeout():
    g = gate()
    for t in range(0, 300, 50):
        assert g.frame(t, 0.98, music=True) == "reject"
    for t in (300, 350, 400):
        out = g.frame(t, 0.98)
    assert out == "listen"
    action, meta = g.finish(540, coherent=True, speech_ms=90)
    assert action == "resume" and meta["reason"] == "silent_drop"
    assert set(meta) == {"score", "reason", "ms", "tts_active", "vad_ok"}
    for t in (2000, 2050, 2100):
        g.frame(t, 1)
    assert g.frame(3300, 0)[0] == "resume"
    assert g.count["silent_drop"] == 2


def test_vad_gate():
    g = Cascade(Config(enabled=True), lambda pcm: False)
    for t in (0, 50, 100):
        assert g.frame(t, 1) == "reject"
    assert g.count["rejected_vad"] == 1


def test_synthetic():
    if not os.getenv("SILERO"):
        pytest.skip("supply pinned model via SILERO")
    from vad import Silero

    vad = Silero(os.environ["SILERO"])
    t = np.arange(28800) / 16000
    noise = np.random.default_rng(1).uniform(-1, 1, len(t))
    for x in (
        t == 0.9,
        noise * 0.05,
        noise * np.exp(-abs(t - 0.9) * 90),
        noise * np.exp(-(((t - 0.9) / 0.12) ** 2)),
        np.zeros_like(t),
    ):
        assert not vad((x * 30000).astype("<i2").tobytes())
    with pytest.raises(ValueError):
        vad(bytes(64002))


def test_ring():
    assert TriggerWindow().feed(bytes(64000)) is None
    r = TriggerWindow(opt_in=True)
    r.feed(bytes(64000))
    r.trigger()
    assert r.feed(bytes(10000)) is None
    assert len(r.feed(bytes(20000))) == 57600
    assert len(r.ring) == 38400


def test_local(tmp_path, monkeypatch):
    monkeypatch.setattr(local, "ROOT", tmp_path / "lab")
    for group in ("positive", "negative"):
        local.save(group, bytes(57600))
        p = next((local.ROOT / group).glob("*.wav"))
        assert p.stat().st_mode & 0o777 == 0o600
        s = 1 if group == "positive" else 0.98
        p.with_suffix(".json").write_text(json.dumps([[t, s] for t in (0, 50, 100)]))
    rows = list(local.curve())
    assert rows[0]["FAR"] == 2000 and rows[0]["FRR"] == 0
    assert rows[-1]["FAR"] == 0 and rows[-1]["FRR"] == 1
    local.profile((0.97, 3))
    local.profile((0.99, 4))
    assert local.hard_config().k == 4
    local.profile(None)
    assert json.loads((local.ROOT / "hard.json").read_text())["k"] == 3
    for _ in range(28):
        local.save("negative", bytes(64000))
    with pytest.raises(BufferError):
        local.save("negative", bytes(64000))
    os.utime(p, (0, time.time() - local.TTL - 1))
    local.clean()
    assert len(list(local.clips())) == 29
    local.clean(True)
    assert not list(local.clips())
    monkeypatch.setattr(local, "BYTES", 48000)
    with pytest.raises(BufferError):
        local.save("positive", bytes(48000))


def test_speech_keeps_asr_alive():
    g = gate()
    for t in (0, 50, 100):
        g.frame(t, 1)
    assert g.frame(500, 0, speech_ms=250) == "pending"
    assert g.finish(5600, coherent=True, speech_ms=2300)[0] == "normal"


def test_capture_off_and_window(tmp_path, monkeypatch):
    root = tmp_path / "private"
    monkeypatch.setattr(local, "ROOT", root)
    monkeypatch.setattr(local, "start_expiry", lambda: None)
    for enabled in (False, True):
        c = local.Collector("negative", opt_in=enabled)
        c.feed(bytes(38400), trigger=True)
        c.feed(bytes(19200))
        assert root.exists() == enabled
    assert next(local.clips()).stat().st_size == 57644
