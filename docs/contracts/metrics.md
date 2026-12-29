# История метрик

`GET /api/metrics?range=1h|24h`. Нужен вход. Без `range` — `1h`. Другое значение — 400.

```json
{
  "range": "1h", "step_s": 30, "points": 120, "start": 1798550000, "now": 1798553600,
  "nodes": {
    "station": {"cpu_pct": [31.2, null], "ram_used_mib": [1190, null], "ram_avail_mib": [800, null], "temp_c": [null, null], "online": [1, null]},
    "edge-01": {"cpu_pct": [8.1, null], "ram_used_mib": [2600, null], "ram_avail_mib": [1040, null], "temp_c": [34.8, null], "online": [1, null]}
  },
  "services": {"piper": {"rss_mib": [154, null]}, "bridge": {"rss_mib": [37, null]}, "router": {"rss_mib": [12, null]}, "panel": {"rss_mib": [7, null]}},
  "tts": {
    "count": [2, 0], "fallback": [0, 0], "fallback_pct": [0, null],
    "piper_ms": {"p50": [640, null], "p95": [900, null]},
    "opus_encode_ms": {"p50": [90, null], "p95": [120, null]},
    "first_audio_ms": {"p50": [820, null], "p95": [1100, null]}
  },
  "summary": {
    "tts": {"count": 13, "fallback": 0, "fallback_pct": 0, "piper_ms": {"p50": 640, "p95": 900}, "opus_encode_ms": {"p50": 90, "p95": 120}, "first_audio_ms": {"p50": null, "p95": null}},
    "reasons": {"ok": 13}
  },
  "memory_kib": 140
}
```

- `1h`: 120 точек по 30 с. `24h`: 144 точки по 10 минут. Индекс 0 самый старый. Все массивы одной длины `points`.
- Пустой отрезок — `null`. Для `count` и `fallback` — `0`, если панель в это время работала, иначе `null`.
- Данные только в памяти процесса, на диск не пишутся, после перезапуска история пустая. Предел памяти 256 КиБ.
- Замер идёт в фоне каждые 30 с независимо от открытых страниц.
- `cpu_pct` — среднее между соседними замерами, поэтому два запроса подряд не дают пустого значения.
- Замеры речи берутся из строк `external_tts` журнала моста, по одному разу на строку.
