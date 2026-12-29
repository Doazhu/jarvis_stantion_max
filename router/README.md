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

## Если GigaChat не отвечает

`failover_after_s` в `router.json`, по умолчанию `3`. Нет ответа за это время, ошибка сети, входа или сервера, `429` или пустой ответ — тот же вопрос с той же ролью уходит в Polza. Такой запрос платный. `0` отключает переход, тогда действует только `primary_timeout_s`.

Отказ модерации в этот переход не входит: им управляет `profanity_fallback_to_think`. Запрос «подумай» идёт в Polza сразу и обратно в GigaChat не переходит. В журнале причина перехода стоит в поле `failover`.

Тесты не обращаются к платным API. Ключи читаются из `/data/jarvis/secrets.env` с правами `0600`, образец в [configs/secrets.env.example](../configs/secrets.env.example).

## Что заменить

- `spotify.regex` и `spotify_tv.go`: псевдонимы `userone` и `usertwo`, значение `YOUR_BLEND_PLAYLIST_ID`.
- `persona/*.md`: сейчас это нейтральные шаблоны.
- `persona/jarvis_state.json`: имя владельца и проекты.

После правки регулярного выражения изменится ревизия правил. Обновите её в тестах `control-ui`.
