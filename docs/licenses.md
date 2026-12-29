# Лицензии

Реестр на 29 декабря 2026 года. Лицензия каждой строки проверена по первоисточнику из её колонки; строки, которые подтвердить не удалось, помечены в таблице прямо. Репозиторий публичный: распространяются только исходники, модели и бинарники в Git не входят.

## Код проекта

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| код `jarvis_stantion_max` | MIT | [LICENSE](../LICENSE) |
| `quasar-bridge` v0.7.2, основа моста | Apache-2.0 | [skrashevich/quasar-bridge](https://github.com/skrashevich/quasar-bridge), [bridge/LICENSE](../bridge/LICENSE) |
| `station-max`, доработки для Станции | MIT | [qprots/station-max](https://github.com/qprots/station-max), снимок [bridge/licenses/station-max-MIT](../bridge/licenses/station-max-MIT) |

## Синтез речи и модели

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| `piper1-gpl` (пакет `piper-tts` 1.9.2, движок) | GPL-3.0-or-later | [OHF-Voice/piper1-gpl](https://github.com/OHF-Voice/piper1-gpl), [COPYING](https://github.com/OHF-Voice/piper1-gpl/blob/main/COPYING) |
| `espeak-ng`, фонемизация внутри Piper | GPL-3.0 | [espeak-ng/espeak-ng](https://github.com/espeak-ng/espeak-ng/blob/master/COPYING) |
| веса Puriso (`ru_puriso2-medium`) | CC BY-NC-SA 4.0 и OpenRAIL-M: только некоммерческое использование, в репозиторий не входят | [карточка модели](https://huggingface.co/dhammagift/piper-ru-puriso), [tts-piper/README.md](../tts-piper/README.md) |
| голос Dmitri (`ru_RU-dmitri-medium`) | не подтверждено: лицензия у каждой модели своя, карточку не проверяли | [rhasspy/piper-voices](https://huggingface.co/rhasspy/piper-voices) |
| `sherpa-onnx` (движок) | Apache-2.0 | [k2-fsa/sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx/blob/master/LICENSE) |
| веса WeSpeaker ResNet34 (VoxCeleb) | CC BY 4.0 на веса, Apache-2.0 только на движок | [wenet-e2e/wespeaker, pretrained](https://raw.githubusercontent.com/wenet-e2e/wespeaker/master/docs/pretrained.md), разбор в [audio-rd/README.md](../audio-rd/README.md) |
| Silero VAD (вес) | MIT | [snakers4/silero-vad](https://raw.githubusercontent.com/snakers4/silero-vad/446da2ad95fc90d67a3b12e12ea3f5410b9b3ec4/LICENSE) |
| `onnxruntime` | MIT | [microsoft/onnxruntime](https://github.com/microsoft/onnxruntime/blob/main/LICENSE) |

## Go

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| `control-ui/src`, `eval` | только стандартная библиотека Go, внешних зависимостей нет | [control-ui/src/go.mod](../control-ui/src/go.mod), [eval/go.mod](../eval/go.mod) |
| `router` | стандартная библиотека плюс `ncruces/go-sqlite3` v0.39.1 и его зависимости | [router/go.mod](../router/go.mod) |
| `ncruces/go-sqlite3` v0.39.1 (SQLite-драйвер роутера) | MIT | [ncruces/go-sqlite3 LICENSE](https://github.com/ncruces/go-sqlite3/blob/main/LICENSE) |
| `ncruces/go-sqlite3-wasm/v6` v6.9.35500 (перевод SQLite на Go) | MIT-0 на перевод; переведённый SQLite сохраняет исходную лицензию (public domain) | [ncruces/go-sqlite3-wasm](https://github.com/ncruces/go-sqlite3-wasm) |
| `ncruces/julianday` v1.0.0 | MIT | [ncruces/julianday](https://github.com/ncruces/julianday) |
| `golang.org/x/sys` v0.51.0 | BSD-3-Clause | [golang.org/x/sys](https://github.com/golang/sys/blob/master/LICENSE) |
| стандартная библиотека Go | BSD-3-Clause | [golang/go LICENSE](https://github.com/golang/go/blob/master/LICENSE) |
| `pion` (WebRTC-стек моста) | MIT | снимки [bridge/licenses/pion-MIT](../bridge/licenses/pion-MIT), [pion/opus](https://github.com/pion/opus) |
| `gopus` (Opus для моста) | BSD-3-Clause по снимку в репозитории; исходный проект с таким именем не подтверждён (несколько одноимённых) | [bridge/licenses/gopus](../bridge/licenses/gopus) |
| `go-aac` (оценка pure-Go AirPlay) | LGPL-3.0 | [skrashevich/go-aac](https://github.com/skrashevich/go-aac) |

## Rust

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| `edge-probe-rs` | собственный код, MIT проекта | [edge-probe-rs/Cargo.toml](../edge-probe-rs/Cargo.toml) |
| `tts-rs` | собственный код, GPL-3.0-or-later | [tts-rs/Cargo.toml](../tts-rs/Cargo.toml), [tts-rs/COPYING](../tts-rs/COPYING) |
| `ort` 2.0.0-rc.15 (обёртка ONNX Runtime в `tts-rs`) | MIT OR Apache-2.0 | [crates.io](https://crates.io/api/v1/crates/ort/2.0.0-rc.15), [pykeio/ort](https://github.com/pykeio/ort) |
| `nix` 0.31.4 | MIT | [crates.io](https://crates.io/api/v1/crates/nix/0.31.4) |
| `subtle` 2.6.1 | BSD-3-Clause | [crates.io](https://crates.io/api/v1/crates/subtle/2.6.1) |
| `libloading` 0.9.1 | ISC | [crates.io](https://crates.io/api/v1/crates/libloading/0.9.1) |
| `unicode-general-category` 1.1.0 | Apache-2.0 | [crates.io](https://crates.io/api/v1/crates/unicode-general-category/1.1.0) |
| `unicode-normalization` 0.1.26 | (MIT OR Apache-2.0) AND Unicode-3.0 | [crates.io](https://crates.io/api/v1/crates/unicode-normalization/0.1.26) |
| `constant_time_eq` | CC0-1.0 OR MIT-0 OR Apache-2.0 | [cesarb/constant_time_eq](https://github.com/cesarb/constant_time_eq), [crates.io](https://crates.io/crates/constant_time_eq) |
| `libc` | MIT OR Apache-2.0 | [rust-lang/libc](https://github.com/rust-lang/libc), [crates.io](https://crates.io/crates/libc) |
| остальные прямые зависимости `tts-rs` (`anyhow`, `hex`, `httparse`, `memmap2`, `parking_lot`, `serde`, `serde_json`, `sha2`, `signal-hook`, `socket2`) | MIT OR Apache-2.0 у каждой, версии в [tts-rs/Cargo.lock](../tts-rs/Cargo.lock), проверки — по crates.io каждой версии | [tts-rs/Cargo.toml](../tts-rs/Cargo.toml) |

## Python (список колёс: tts-piper/requirements.sha256)

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| `numpy` | BSD-3-Clause | [numpy/numpy LICENSE.txt](https://github.com/numpy/numpy/blob/main/LICENSE.txt) |
| `pathvalidate` | MIT | [thombashi/pathvalidate](https://github.com/thombashi/pathvalidate/blob/master/LICENSE) |
| `flatbuffers` | Apache-2.0 | [google/flatbuffers](https://github.com/google/flatbuffers/blob/master/LICENSE) |
| `packaging` | Apache-2.0 OR BSD-2-Clause | [pypa/packaging](https://github.com/pypa/packaging/blob/main/LICENSE) |
| `protobuf` | BSD-3-Clause | [protocolbuffers/protobuf](https://github.com/protocolbuffers/protobuf/blob/main/LICENSE) |

## Интерфейс и Java

| Компонент | Лицензия | Первоисточник |
|---|---|---|
| веб-интерфейс панели | внешних библиотек нет: чистые HTML, CSS и JavaScript, иконки собственные | [control-ui/src/web/](../control-ui/src/web/) |
| `VoiceCheck.jar` | собственный код; собирается JDK 17, JDK в поставку не входит | [control-ui/voicecheck/](../control-ui/voicecheck/) |

## Замечания

- `piper1-gpl`, `espeak-ng` — GPL-3.0; `go-aac` — LGPL-3.0; `tts-rs` — GPL-3.0-or-later: тексты лицензий — по ссылкам в таблицах выше.
- Веса Puriso лицензированы как CC BY-NC-SA 4.0 и OpenRAIL-M (некоммерческое использование), в Git не входят.
- WeSpeaker: набор VoxCeleb имеет отдельные условия на исходные записи, разбор — в [audio-rd/README.md](../audio-rd/README.md).
