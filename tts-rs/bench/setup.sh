#!/bin/sh
set -eu
mkdir -p work
uv venv --python 3.14 .venv
uv pip install piper-tts==1.9.2 onnxruntime==1.32.0 numpy==2.5.5 onnx==1.24.0 scipy==1.18.1 sherpa-onnx==2.0.4
uv pip install --no-deps --python-platform aarch64-unknown-linux-gnu --target work/arm onnxruntime==1.32.0
for suffix in .onnx .onnx.json; do
    curl -fsSL "https://huggingface.co/rhasspy/piper-voices/resolve/main/ru/ru_RU/dmitri/medium/ru_RU-dmitri-medium$suffix" -o "work/model$suffix"
done
curl -fsSL https://raw.githubusercontent.com/snakers4/silero-vad/446da2ad95fc90d67a3b12e12ea3f5410b9b3ec4/src/silero_vad/data/silero_vad.onnx -o work/silero_vad.onnx
curl -fsSL https://github.com/k2-fsa/sherpa-onnx/releases/download/speaker-recongition-models/wespeaker_en_voxceleb_resnet34.onnx -o work/wespeaker_en_voxceleb_resnet34.onnx
printf '%s\n' \
    '9ed9941bac7373f2ec1be36627e0e71a349a59ca5522d4363fd50701db05193a  work/model.onnx' \
    'c3741c9c1558fc38e902fd80d39155c32a7d019d7d17e3a43eac66b7bd3fbe09  work/model.onnx.json' \
    'f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31  work/silero_vad.onnx' \
    '6928c40c3b5c695352998c261cb6f2250c4e52a991e324c0f63c2e10fe7c31f8  work/wespeaker_en_voxceleb_resnet34.onnx' | sha256sum -c -
git clone --filter=blob:none --no-checkout https://github.com/espeak-ng/espeak-ng.git espeak-src
git -C espeak-src checkout 724808c5a83f9ef95fdd0db886ba7ba537ff224a
for arch in x64 arm; do
    set --
    if [ "$arch" = arm ]; then
        set -- -DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=aarch64 -DCMAKE_C_COMPILER=aarch64-linux-gnu-gcc
    fi
    cmake -S espeak-src -B "work/es-$arch" -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=ON -DENABLE_TESTS=OFF -DUSE_ASYNC=OFF -DUSE_LIBSONIC=OFF -DUSE_LIBPCAUDIO=OFF -DUSE_SPEECHPLAYER=OFF -DUSE_MBROLA=OFF "$@"
    cmake --build "work/es-$arch" --target espeak-ng -j2
done
