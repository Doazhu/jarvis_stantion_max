# Образцы настроек

Скопируйте файл, уберите из имени `.example`, замените `CHANGE_ME` и поставьте права `0600`.

| Файл | Куда |
|---|---|
| `bridge.example.json` | `/data/local/jarvis-bridge/config.test.json` на Станции |
| `llm.example.json` | `/data/quasar-bridge/llm.json` |
| `runtime.env.example` | `/data/quasar-bridge/runtime.env` |
| `router.example.json` | `/data/jarvis/router.json` |
| `secrets.env.example` | `/data/jarvis/secrets.env` |
| `customizations.example.json` | `/data/local/jarvis-options/customizations.json` |
| `persona/*.example.md` | `/data/jarvis/persona/` |
| `voice.example.json` | `~/.jarvis-piper/voice.json` на Redmi |
| `redmi/start-jarvis.example` | `~/.termux/boot/start-jarvis`, права `0700` |
| `redmi/watch.example.py` | `~/.ha-jarvis/watch.py` |

## Длины инструкций в правилах 0, 3 и 4

У правил `jarvis_spotify_tv_aliases`, `jarvis_local_playback` и `jarvis_local_playback_bare` в рабочей системе одинаковая инструкция: 172 символа, 297 байт в UTF-8. В образце и тестах вместо неё стоит только метка `JARVIS_LOCAL_EXEC`, 17 символов. Маршрутизатор узнаёт локальную команду по этой метке, поэтому сохраните её в своём тексте.

У правила 1, `jarvis_think`, инструкция совпадает: `JARVIS_THINK`, 12 символов.

Инструкции личности заменены короткими шаблонами. Их длина и ответы моделей будут отличаться от рабочей системы.

Ключ `DEEPSEEK_API_KEY` используется для глубокой модели через совместимый API. Адрес и имя модели заданы в `router/internal/providers` и `router.json`.

Путь `token_file` в мосте указывает на файл, а не на сам токен.
