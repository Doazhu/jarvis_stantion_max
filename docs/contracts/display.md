# Экран и кольцо

Запросы, коды и формат кадра описаны в [README панели](../../control-ui/README.md), раздел «Экран и кольцо». Они заморожены.

- `GET /api/display/config`, `POST /api/display/config`
- `GET /api/display/frame`
- `POST /api/display/preview-state`

Состояния: `idle`, `listening`, `thinking`, `speaking`, `fallback`, `mute`, `error`, `night`, `guest`.
Сцены: `clock`, `weather`, `jarvis_state`, `audio_level`, `ticker`, `custom_bitmap`, `off`.
Паттерны кольца: `solid`, `breathe`, `comet`, `vu_arc`, `split_stereo`, `pulse_alert`, `off`.

Свой кадр — 16 строк по 25 hex-знаков, каждый знак — номер цвета в палитре. Палитра от 1 до 16 цветов, кадров от 0 до 4, `fps` от 1 до 10.

В этом API `hardware_active` всегда равен `false`. Прежние настройки действуют только в архиве макетов. «Экран» и «Обзор» используют общий предпросмотр Студии. Для вывода на матрицу используйте [Студию](studio.md). Она передаёт GIF владельцу `fb4` через SDK и отдельно сообщает состояние доставки.
