# Piper на Redmi

Синтез работает в Ubuntu внутри PRoot, HTTP-сервер слушает `127.0.0.1:18095`. Станция получает его через обратный SSH-канал.

| Параметр | Значение |
|---|---|
| Piper | 1.9.2 |
| `MALLOC_ARENA_MAX` | 2 |
| `MALLOC_TRIM_THRESHOLD_` | 262144 |
| потоки ONNX | `intra=4`, `inter=1` |
| старт | от 950 МБ доступной памяти |
| предел процесса | 320 МБ RSS |

## Модели

В репозитории их нет.

| Голос | Файл | SHA-256 |
|---|---|---|
| Puriso | [ru_puriso2-medium.onnx](https://huggingface.co/dhammagift/piper-ru-puriso/blob/4f826cf39157118a2854f0b825917c1f83a342e7/ru_puriso2-medium.onnx) | `7297a037d662068bcd23008df83455a6590891f8538a43dbddd6030592b75f95` |
| Puriso | [ru_puriso2-medium.onnx.json](https://huggingface.co/dhammagift/piper-ru-puriso/blob/4f826cf39157118a2854f0b825917c1f83a342e7/ru_puriso2-medium.onnx.json) | `af3c323b8895ba6d982cba44dd63cca4ea603ec2c67587168e8ab3d81d9ac3fd` |
| Dmitri | [ru_RU-dmitri-medium.onnx](https://huggingface.co/rhasspy/piper-voices/blob/main/ru/ru_RU/dmitri/medium/ru_RU-dmitri-medium.onnx) | `9ed9941bac7373f2ec1be36627e0e71a349a59ca5522d4363fd50701db05193a` |
| Dmitri | [ru_RU-dmitri-medium.onnx.json](https://huggingface.co/rhasspy/piper-voices/blob/main/ru/ru_RU/dmitri/medium/ru_RU-dmitri-medium.onnx.json) | `c3741c9c1558fc38e902fd80d39155c32a7d019d7d17e3a43eac66b7bd3fbe09` |

Суммы ONNX сверены с карточками Hugging Face 24 декабря 2026 года.

Puriso распространяется под CC BY-NC-SA 4.0 и OpenRAIL-M: использование только некоммерческое, с указанием автора и ограничениями лицензии ([карточка модели](https://huggingface.co/dhammagift/piper-ru-puriso)).

## Раскладка

```text
~/piper-runtime/                     в PRoot это /pbench
~/piper-runtime/site/                пакеты Python
~/piper-runtime/packages/<голос>/    модель и её JSON
~/.jarvis-piper/                     код, права 0700, в PRoot это /voice
~/.jarvis-piper/voice.json           из voice.example.json, права 0600
~/.ssh/id_ha_station                 ключ для Станции
~/.ssh/known_hosts_ha_station        проверенный ключ узла
```

Список колёс Python с суммами: [requirements.sha256](requirements.sha256). Он рассчитан на Python 3.14 и ARM64.

## Управление

```sh
export JARVIS_STATION_IP=<адрес Станции>
cd ~/.jarvis-piper
python3 control.py start < token.sha256
python3 control.py tunnel
python3 control.py status
python3 control.py stop
```

`start` читает SHA-256 токена. Сам токен лежит только на Станции в `/data/local/jarvis-tts/puriso.token` с правами `0600`:

```sh
umask 077; T=$(openssl rand -hex 32)
printf '%s' "$T" | shasum -a 256 | cut -d' ' -f1 > token.sha256
```

Перед запуском проверяются Home Assistant на `8123` и канал `18090`.

## Отличие от установленной версии

На телефоне `control.py` сверяет заранее записанные номера процессов и перестаёт работать после перезапуска Home Assistant. Здесь процессы ищутся по командной строке, UID сверяется с владельцем домашнего каталога, адрес Станции берётся из окружения. Этот вариант на устройстве не запускался.
