# Доп. серверы

`GET /api/nodes` и `nodes.json` описаны в [README панели](../../control-ui/README.md). Здесь только ответ пробника и доступ к нему.

## `GET /healthz`

```json
{
  "status": "online",
  "metrics": {
    "cpu_pct": 12.5, "load": 0.49,
    "ram_used_mib": 2600, "ram_avail_mib": 1040, "ram_total_mib": 3654,
    "swap_free_mib": 448, "swap_total_mib": 1827,
    "temp_c": 34.8, "temp_source": "soc",
    "uptime_s": 90210, "disk_free_mib": 81920, "disk_total_mib": 112000,
    "net_rx_kib_s": 12.4, "net_tx_kib_s": 3.1
  },
  "services": [
    {"name": "piper", "pid": 24635, "port": 18095, "health": "ok", "latency_ms": 4, "rss_mib": 154, "uptime_s": 1200}
  ]
}
```

- `status`: `online` или `degraded`. `degraded` — хотя бы один сервис не ответил.
- `health`: `ok` или `down`. `temp_source`: `soc`, `battery` или пустая строка.
- Каждое число может быть `null`. `net_*` новые, старый пробник их не отдаёт.
- Сервисов не больше 16, имя `^[a-z0-9][a-z0-9._-]{0,31}$`. Ответ до 32 КиБ, кэш 2 с.
- `cpu_pct` считает фоновый замер с шагом не меньше 1 с. Первый ответ после старта может быть `null`.

## Доступ

- Пробник слушает `127.0.0.1`. Другой адрес разрешён только вместе с `--token-file`.
- Файл с токеном: права `0600`, владелец — текущий пользователь, 64 hex-знака. Запрос: `Authorization: Bearer <токен>`, сравнение за постоянное время.
- Нет токена или он неверный — 401 без тела. Другой путь — 404, другой метод — 405.
- Панель: необязательное поле узла `probe.auth: "token"`. Сам токен лежит в `hub/node-tokens/<id>.token` с правами `0600`. В `nodes.json`, в ответы API и журналы он не попадает.
