# Образцы настроек

Скопируйте файл, уберите из имени `.example`, замените `CHANGE_ME` и поставьте права `0600`.

| Файл | Куда |
|---|---|
| `bridge.example.json` | `/data/local/jarvis-bridge/config.test.json` на Станции |
| `llm.example.json` | `/data/quasar-bridge/llm.json` |
| `runtime.env.example` | `/data/quasar-bridge/runtime.env` |
| `router.example.json` | `/data/jarvis/router.json` |
| `tools.example.json` | `/data/jarvis/tools.json` |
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

## Инструменты маршрутизатора (`tools.json`)

Без файла `/data/jarvis/tools.json` все инструменты выключены, а ответы маршрутизатора не меняются. Файл настроек и файлы токенов (`token_file`) должны иметь права `0600` (для `notes.db` права `0600` выставляются автоматически).

Ограничения текущей версии:

- Напоминания сохраняются в `notes.db` и зачитываются в утреннем и вечернем брифинге (просроченные помечаются отдельно). Фонового планировщика и самостоятельного срабатывания по времени нет.
- `sounds`: воспроизведение требует указания `bridge_url`. Автоматическое приглушение музыки отключено, потому что на `127.0.0.1:4545` есть только команды громкости (`vol_up`, `vol_down`, `vol_set`, `mute`) и нет пары команд сохранения и возврата уровня (`duck`/`unduck`).
- `servers.restart_url`: маршрутизатор запрашивает одноразовый трёхзначный PIN и умеет отправить POST на `restart_url`, но принимающая сторона на сервере TTS пока не развёрнута.
- `mcp`: встроенный в маршрутизатор клиент (`mcp_call`) поддерживает только HTTP JSON-RPC 2.0 с белым списком инструментов и фоновой проверкой `tools/list` раз в 60 с; голосовой команды для вызова MCP в маршрутизаторе нет. Для полноценных MCP-серверов используйте существующий клиент в `bridge` (`mcp_servers` в `bridge.example.json`).

