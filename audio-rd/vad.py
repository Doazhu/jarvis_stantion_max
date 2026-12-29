"""Silero 16 kHz PCM16 LE. State and context reset on every candidate."""

import hashlib
from pathlib import Path
import numpy as np
import onnxruntime as ort


class Silero:
    def __init__(self, path):
        model = Path(path).read_bytes()
        if (
            hashlib.sha256(model).hexdigest()
            != "f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31"
        ):
            raise ValueError("unexpected Silero model")
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = opts.inter_op_num_threads = 1
        self.net = ort.InferenceSession(model, opts, providers=["CPUExecutionProvider"])

    def __call__(self, pcm):
        if not 0 < len(pcm) <= 64000 or len(pcm) % 2:
            raise ValueError("expected at most 2s PCM16")
        x = np.frombuffer(pcm, "<i2").astype("float32") / 32768
        data = np.pad(x, (64, -len(x) % 512))
        state = np.zeros((2, 1, 128), np.float32)
        run = 0
        for i in range(0, len(x), 512):
            p, state = self.net.run(
                None,
                dict(
                    input=data[None, i : i + 576],
                    state=state,
                    sr=np.array(16000, np.int64),
                ),
            )
            run = run + 1 if p.item() >= 0.5 else 0
            if run >= 5:
                return True
        return False


if __name__ == "__main__":
    import sys, resource, time

    def rss():
        return resource.getrusage(resource.RUSAGE_SELF).ru_maxrss / (
            1048576 if sys.platform == "darwin" else 1024
        )

    before = rss()
    t = time.perf_counter()
    vad = Silero(sys.argv[1])
    print("load_ms", round(1000 * (time.perf_counter() - t), 2))
    pcm = np.random.default_rng(42).integers(-500, 501, 28800, dtype="<i2").tobytes()
    vad(pcm)
    cpu = time.process_time()
    elapsed = []
    for _ in range(100):
        t = time.perf_counter()
        vad(pcm)
        elapsed.append(1000 * (time.perf_counter() - t))
    print(
        "cpu_ms",
        round((time.process_time() - cpu) * 10, 2),
        "p50/p95_ms",
        np.percentile(elapsed, [50, 95]).round(2),
        "peak/delta_MiB",
        round(rss(), 2),
        round(rss() - before, 2),
    )
