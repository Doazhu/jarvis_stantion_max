"""Experimental only. The caller keeps enrollment in memory."""

import hashlib
from pathlib import Path


def match(path, reference, pcm, *, threshold, speaker_rd=False):
    if not speaker_rd:
        return False
    import numpy as np
    import sherpa_onnx as so

    if (
        hashlib.sha256(Path(path).read_bytes()).hexdigest()
        != "6928c40c3b5c695352998c261cb6f2250c4e52a991e324c0f63c2e10fe7c31f8"
    ):
        raise ValueError("unexpected speaker model")
    if not 0 < threshold <= 1:
        raise ValueError("calibrated cosine threshold required")
    net = so.SpeakerEmbeddingExtractor(
        so.SpeakerEmbeddingExtractorConfig(
            model=str(path), num_threads=1, provider="cpu"
        )
    )

    def embedding(data):
        stream = net.create_stream()
        stream.accept_waveform(
            16000, np.frombuffer(data, "<i2").astype("float32") / 32768
        )
        stream.input_finished()
        if not net.is_ready(stream):
            return None
        vec = np.asarray(net.compute(stream))
        norm = np.linalg.norm(vec)
        return vec / norm if norm else None

    a, b = embedding(reference), embedding(pcm)
    return a is not None and b is not None and bool(a @ b >= threshold)
