# Маршрутизатор

`jarvis-router` принимает запросы моста на `127.0.0.1:8090`, выбирает быструю или глубокую модель и исполняет локальные команды.

- `internal/providers` — GigaChat с проверкой корневого сертификата НУЦ, обновление токена OAuth, DeepSeek, распознавание отказов.
- `localexec.go`, `internal/tvctl`, `media-helper` — управление Spotify TV через MediaController.
- `profanity.go`, `persona.go`, `memory.go` — зеркальная лексика, шаблоны личности, защита от повторов.
- `internal/options`, `voice_options.go` — шесть флагов по мотивам OpenStation.
- `panel.go` — закрытый Unix-сокет метаданных `/data/jarvis/jarvis-control.sock`, права `0600`. Ключи, инструкции и реплики через него не отдаются.

```sh
go test ./...
./build.sh
```

Тесты не обращаются к платным API. Ключи читаются из `/data/jarvis/secrets.env` с правами `0600`, образец в [configs/secrets.env.example](../configs/secrets.env.example).

## Что заменить

- `spotify.regex` и `spotify_tv.go`: псевдонимы `userone` и `usertwo`, значение `YOUR_BLEND_PLAYLIST_ID`.
- `persona/*.md`: сейчас это нейтральные шаблоны.
- `persona/jarvis_state.json`: имя владельца и проекты.

После правки регулярного выражения изменится ревизия правил. Обновите её в тестах `control-ui`.
