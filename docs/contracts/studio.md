# Студия и дополнения

Студия рисует макет. На `fb4` и `fb5` панель не пишет: их держит `com.yandex.io.sdk`. Экран монохромный, у точки есть только яркость `0–100`. Цвет есть только у кольца.

## Хранение

| Ресурс | Файл на панели | Предел |
|---|---|---|
| `studio` | `studio.json` | 40 КиБ |
| `addons` | `addons.json` | 128 КиБ, до 12 наборов по 48 КиБ |

Чтение и запись идут через общий `read` и `save`: ревизия, подтверждение, копия прошлой версии, атомарная замена. Ответ чтения — `{"rev","value","notice"}`. Если файл испорчен, приходит заводское значение и текст в `notice`. Операция `pack-check` проверяет набор и ничего не сохраняет.

Копии `studio`, `addons` и `audio` лежат не в `backups`, а рядом, в `backups-addon`. Панель без дополнения отказывается показывать весь список копий, если встретит в `backups` незнакомый ресурс, поэтому туда они не попадают.

### Откат на старую панель

Копии мешать не будут, чистить ничего не нужно: старая панель не читает ни `backups-addon`, ни `studio.json`, `addons.json`. После обратного обновления копии снова видны. Если их нужно убрать совсем, при остановленной панели:

```sh
mv <каталог панели>/backups-addon <каталог панели>/backups-addon.off
```

На Станции — то же в каталоге узла, под root.

## Размер интерфейса

Предел для `control-ui/src/web/*` — 320 КиБ несжатыми, за ним следит `TestWebStaysSafe`.

## Набор `jarvis-pack`

Готовый пример: [addon-example.json](addon-example.json). Встроенные наборы лежат в `control-ui/src/web/pack-*.json` и проходят ту же проверку.

- `format` — `jarvis-pack`, `version` — `1`.
- `id` — `[a-z][a-z0-9-]{0,31}`. Имена `weather`, `music`, `jarvis`, `faces` заняты.
- `scenes`, `faces`, `rings` — до 24 каждого, хотя бы один элемент.
- Сцена: `id`, `title`, `group` (`weather`, `music`, `jarvis`, `face`, `own`), `speed` `1–100`, `brightness` `0–100`, `layers` до 16, необязательное `ring`.
- Циферблат: `clock` (`font` — `3x5`, `4x6`, `large`, `compact`; `hours` — `12` или `24`; `colon` — `blink`, `breathe`, `steady`), `widgets`, `rotate_s` `2–60`.
- Лишнее или неверное поле — отказ с путём до поля. Кода, ссылок и разметки в формате нет.

| Слой | Обязательные поля | Необязательные |
|---|---|---|
| `sprite` | `rows` | `x y vx vy sway_x sway_y sway_ms wrap wind` |
| `frames` | `items ms` | `x y fade` |
| `particles` | `count vx vy` | `length sway_x sway_ms twinkle wind seed x y w h` |
| `noise` | `scale` | `vx vy cut wind seed x y w h` |
| `fill` | `from to` | `dir x y w h` |
| `bars` | `count` | `gap anchor peaks x y w h` |
| `wave` | `y amp cycles` | `source ms thick x w` |
| `ripple` | `x y r ms` | `count thick` |
| `circle` | `x y r` | `fill thick` |
| `orbit` | `x y rx ry count ms` | `tail` |
| `text` | `text` или `value` | `font x y w align scroll` |
| `progress` | `value x y w h` | `ms` |

У любого слоя есть `level` `0–100` и `mod` — `{"wave","period_ms","min","phase","duty"}`, где `wave` — `sine`, `triangle`, `blink`, `beat`, `level`, `flash`. В `rows` знак `.` — точка погашена, `#` — полная яркость, `0–9` — ступени между ними. Точные пределы чисел заданы в `control-ui/src/studio/pack.go`.

## Кольцо

`{"pattern","from","to","speed","tail","brightness","night_max","reverse"}`. Рисунки: `solid`, `breathe`, `comet`, `dual_orbit`, `rainbow_soft`, `gradient_spin`, `vu_arc`, `stereo_balance`, `countdown_ring`, `pulse_alert`, `off`. Цвета — `#RRGGBB` заглавными.

Состояния: `idle`, `listening`, `thinking`, `speaking`, `timer`, `notify`, `fallback`, `guest`, `night`, `mute`. Для каждого задаются сцена и кольцо. Для музыки они задаются отдельно, в `music`.

## Свои кадры

Файл обмена — `{"format":"jarvis-frames","version":1,"fps","fade","frames"}`. В `frames` от 1 до 8 кадров по 16 строк из 25 целых чисел `0–100`. `fps` — `1–30`, `fade` — `0–100`.
