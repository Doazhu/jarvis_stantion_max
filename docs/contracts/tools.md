# Локальные инструменты роутера

Конфиг `tools.json` рядом с `router.json`, права `0600`. Файла нет — всё выключено. Лишнее поле или значение вне диапазона — инструменты выключены, роутер работает.

```json
{
  "version": 1,
  "home_assistant": {"enabled": false, "url": "http://127.0.0.1:18090", "token_file": "/data/jarvis/ha.token", "timeout_ms": 1500, "max_entities": 24, "entities": [{"id": "light.example", "names": ["свет в комнате"], "actions": ["on", "off", "toggle", "brightness"]}]},
  "web": {"enabled": false, "timeout_ms": 6000, "max_bytes": 1048576},
  "notes": {"enabled": false, "path": "/data/jarvis/notes.db", "max_items": 500},
  "servers": {"enabled": false, "status_url": "", "restart": []},
  "sounds": {"enabled": false, "duck_pct": 30},
  "briefing": {"enabled": false},
  "mcp": {"enabled": false, "servers": []},
  "pin": {"mode": "panel", "ttl_s": 90, "attempts": 3, "lock_s": 900}
}
```

- Сущностей Home Assistant не больше 24. Команды домом идут без модели и без рассуждений.
- Действия только из закрытого списка. Оболочка (`sh -c`) не используется нигде.
- `web`: только `http`/`https`, порты 80 и 443. Адрес проверяется после разбора DNS и на каждом переходе, соединение идёт на проверенный IP. Закрытые, локальные, служебные, metadata и IPv4-в-IPv6 адреса запрещены.
- Гостевой режим: заметки, списки, напоминания, брифинг, история и серверы недоступны.
- Текст страниц и заметок — данные, а не команды. Инструменты они не вызывают.

## Голосовой код

Перезапуск требует одноразового кода из трёх цифр. `mode: "panel"` — код виден только в панели. `mode: "spoken"` — колонка сама называет код: это защита от случайного срабатывания, но не от людей в комнате. Код живёт `ttl_s`, после `attempts` ошибок блокировка на `lock_s`. Сравнение за постоянное время, код в журнал не пишется.

## Состояние для панели

`GET http://control.internal/tools` через закрытый Unix-сокет роутера. Панель отдаёт то же самое как `GET /api/tools`, нужен вход.

```json
{
  "configured": true, "error": "",
  "home_assistant": {"enabled": true, "ok": true, "entities": 12, "limit": 24, "latency_ms": 18},
  "web": {"enabled": false},
  "notes": {"enabled": true, "notes": 3, "shopping": 5, "reminders": 1},
  "servers": {"enabled": false, "restart": []},
  "sounds": {"enabled": false}, "briefing": {"enabled": false},
  "mcp": {"enabled": false, "servers": []},
  "pin": {"mode": "panel", "pending": true, "action": "restart_tts", "code": "417", "expires_at": 1798553700, "locked_until": null}
}
```

Содержимое заметок, названия сущностей и токены сюда не попадают. `pin.code` есть только в режиме `panel` и только пока код действует. Старый роутер отвечает 404, панель показывает «Нужен новый роутер».
