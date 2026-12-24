# Станция Макс · правило №2 · 22 декабря 2026 года

## [Сделано]

В `/data/quasar-bridge/config.json` изменено только `routing.rules[2].match.regex` для `yandex_services`. SHA-256 всех строк, кроме 106-й, одинаков для исходного файла и кандидата. Перед заменой проверено содержание строки 106, после замены весь файл совпал с кандидатом. Подмена через rename и SIGHUP. Перезапусков и запросов к моделям не было.

## [Сырой вывод-доказательство]

```text
backup=/data/local/tmp/yandex-services.<id>/config.json
directory_mode=700
original_sha256=cd8572dbb260c4c31b09b964001936cbdce1620b0a679289e1a898177678dda3
diff_lines=1 line=106
configuration is valid
routing_revision_before=9d093df04c17b712
applied=atomic signal=SIGHUP
HTTP/1.1 200 OK
"routing_rules":12
"routing_default_route":"llm"
"routing_classifier_enabled":false
"conversation_log_enabled":false
"routing_revision":"742a1af71b2b23f3"
bridge=<pid> router=<pid>
16b3fd5f541cd55bcdfa5f62ad8767d285f7b0fd9325111947f5b662f58d2c52  /data/quasar-bridge/config.json
u:object_r:system_data_file:s0 /data/quasar-bridge/config.json
644:2000:2000
```

### Diff единственного изменённого поля в JSON

```diff
--- /data/quasar-bridge/config.json (до)
+++ /data/quasar-bridge/config.json (после)
@@ -106 +106 @@
-          "regex": "^[\\s\\p{Z}]*(?:джарвис[\\s\\p{Z},.:;!?…—–]+)?(?:пожалуйста[\\s\\p{Z},.:;!?…—–]+)?(?:(?:скажи|покажи|подскажи|назови)[\\s\\p{Z},.:;!?…—–]+)?(?:(?:сколько (?:сейчас |теперь )?(?:времени|часов)|который (?:сейчас )?час|(?:точное |текущее )?время|какое (?:сейчас |сегодня )?(?:время|число)|(?:время|дата) (?:сейчас|сегодня)|(?:какая |какой )?(?:сегодня |завтра |сейчас )?(?:дата|день(?: недели)?)|день недели|сегодня какое число|какое число сегодня|(?:дата|число|час) сегодня)(?: (?:сегодня|сейчас|в [а-яё -]+))?|(?:сделай |чуть |немного |сделай чуть )?(?:по)?(?:громче|тише)(?: на [а-яё0-9 ]+)?|(?:прибавь|убавь|уменьши|увеличь|поставь|сделай|измени|установи) (?:громкость|звук)(?: на [а-яё0-9 ]+)?|громкость(?: [а-яё0-9 ]+)?|не\\s+включай\\s+музыку|что\\s+было\\s+дальше|радио|песню|как называется этот трек)(?:[\\s\\p{Z},.:;!?…—–]+пожалуйста)?[\\s\\p{Z},.:;!?…—–]*$|(?:^|[^\\p{L}\\p{N}_])(?:погод(?:а|у|е|ой|ы)|прогноз(?:а|ом|е)?|таймер[а-яё]*|будильник[а-яё]*|напоминани[а-яё]*|напомни(?:те|ть)?|который\\s+час|сколько\\s+времени)(?:[^\\p{L}\\p{N}_]|$)"
+          "regex": "^[\\s\\p{Z}]*(?:джарвис[\\s\\p{Z},.:;!?…—–]+)?(?:пожалуйста[\\s\\p{Z},.:;!?…—–]+)?(?:(?:скажи|покажи|подскажи|назови)[\\s\\p{Z},.:;!?…—–]+)?(?:(?:сколько (?:сейчас |теперь )?(?:времени|часов)|который (?:сейчас )?час|(?:точное |текущее )?время|какое (?:сейчас |сегодня )?(?:время|число)|(?:время|дата) (?:сейчас|сегодня)|(?:какая |какой )?(?:сегодня |завтра |сейчас )?(?:дата|день(?: недели)?)|день недели|сегодня какое число|какое число сегодня|(?:дата|число|час) сегодня)(?: (?:сегодня|сейчас|в [а-яё -]+))?|(?:сделай |чуть |немного |сделай чуть )?(?:по)?(?:громче|тише)(?: на [а-яё0-9 ]+)?|(?:прибавь|убавь|уменьши|увеличь|поставь|сделай|измени|установи) (?:громкость|звук)(?: на [а-яё0-9 ]+)?|громкость(?: [а-яё0-9 ]+)?|не\\s+включай\\s+музыку|что\\s+было\\s+дальше|радио|песню|как называется этот трек|сколько время|разбуди(?: меня)? (?:в|через) \\S.*|засеки (?:пол(?:часа|минуты)|(?:\\d+|[а-яё]+) (?:секунд[уы]?|минут[уы]?|час(?:а|ов)?))|хватит|перестань|(?:добавь|запиши) в список покупок \\S.*|что (?:в списке покупок|на улице)|список покупок|(?:будет|пойд[её]т) ли дождь|какая температура(?: (?:сейчас|сегодня|завтра|на улице))?|курс (?:доллара|евро|юаня)|(?:сколько|какие) пробки|(?:выключи|включи) звук|без звука|повтори,? что сказал(?:а)?)(?:[\\s\\p{Z},.:;!?…—–]+пожалуйста)?[\\s\\p{Z},.:;!?…—–]*$|(?:^|[^\\p{L}\\p{N}_])(?:погод(?:а|у|е|ой|ы)|прогноз(?:а|ом|е)?|таймер[а-яё]*|будильник[а-яё]*|напоминани[а-яё]*|напомни(?:те|ть)?|который\\s+час|сколько\\s+времени)(?:[^\\p{L}\\p{N}_]|$)"
```

### Результаты моделирования правил

Кандидат проверен по декодированному regex на Mac. Для каждого набора JS и ripgrep совпали по всем проверенным условиям regex. Повторная проверка в Go дала те же итоговые правила. Это статический тест, без аудио и обращения к облачным моделям. Наборы вариантов включают исходные фразы.

| Набор | JS и ripgrep | Go regexp |
|---|---:|---:|
| Основной | 57/57 | 57/57 |
| Основной с вариантами | 228/228 | 228/228 |
| Регрессия | 200/200 | 200/200 |
| Дополнения и алиасы | 65/65 | 65/65 |
| Дополнения с вариантами | 260/260 | 260/260 |

### Контрольные фразы

| Фраза из набора тестов | Победившее правило | Маршрут моста |
|---|---|---|
| который сейчас час | 2 · `yandex_services` | `yandex` |
| сколько время | 2 · `yandex_services` | `yandex` |
| сколько времени | 2 · `yandex_services` | `yandex` |
| какая сегодня дата | 2 · `yandex_services` | `yandex` |
| какой день недели | 2 · `yandex_services` | `yandex` |
| сколько времени в Токио | 2 · `yandex_services` | `yandex` |
| какая дата | 2 · `yandex_services` | `yandex` |
| поставь будильник на 7 утра | 2 · `yandex_services` | `yandex` |
| разбуди меня в 8 | 2 · `yandex_services` | `yandex` |
| разбуди через полчаса | 2 · `yandex_services` | `yandex` |
| какие у меня будильники | 2 · `yandex_services` | `yandex` |
| отмени будильник | 2 · `yandex_services` | `yandex` |
| сколько сейчас времени | 2 · `yandex_services` | `yandex` |
| удали все будильники | 2 · `yandex_services` | `yandex` |
| перенеси будильник на 9 | 2 · `yandex_services` | `yandex` |
| хватит | 2 · `yandex_services` | `yandex` |
| поставь таймер на 5 минут | 2 · `yandex_services` | `yandex` |
| засеки 10 минут | 2 · `yandex_services` | `yandex` |
| сколько осталось на таймере | 2 · `yandex_services` | `yandex` |
| останови таймер | 2 · `yandex_services` | `yandex` |
| назови текущее время | 2 · `yandex_services` | `yandex` |
| отмени таймер | 2 · `yandex_services` | `yandex` |
| удали таймер | 2 · `yandex_services` | `yandex` |
| таймер на паузу | 2 · `yandex_services` | `yandex` |
| напомни через час выпить воды | 2 · `yandex_services` | `yandex` |
| напомни завтра в 10 позвонить маме | 2 · `yandex_services` | `yandex` |
| какие у меня напоминания | 2 · `yandex_services` | `yandex` |
| удали напоминание | 2 · `yandex_services` | `yandex` |
| отмени напоминание | 2 · `yandex_services` | `yandex` |
| добавь в список покупок молоко | 2 · `yandex_services` | `yandex` |
| что в списке покупок | 2 · `yandex_services` | `yandex` |
| какая погода | 2 · `yandex_services` | `yandex` |
| что на улице | 2 · `yandex_services` | `yandex` |
| будет ли дождь | 2 · `yandex_services` | `yandex` |
| прогноз погоды на завтра | 2 · `yandex_services` | `yandex` |
| какая температура | 2 · `yandex_services` | `yandex` |
| курс доллара | 2 · `yandex_services` | `yandex` |
| сколько пробки | 2 · `yandex_services` | `yandex` |
| громче | 2 · `yandex_services` | `yandex` |
| тише | 2 · `yandex_services` | `yandex` |
| погромче | 2 · `yandex_services` | `yandex` |
| потише | 2 · `yandex_services` | `yandex` |
| громкость на 5 | 2 · `yandex_services` | `yandex` |
| громкость 40 процентов | 2 · `yandex_services` | `yandex` |
| выключи звук | 2 · `yandex_services` | `yandex` |
| без звука | 2 · `yandex_services` | `yandex` |
| повтори что сказала | 2 · `yandex_services` | `yandex` |
| перестань | 2 · `yandex_services` | `yandex` |
| подумай, который сейчас час | 1 · `jarvis_think` | `llm` |
| подумай, какая погода | 1 · `jarvis_think` | `llm` |
| не включай музыку | 2 · `yandex_services` | `yandex` |
| кто такой диджей | 11 · `jarvis_default` | `llm` |
| кто говорит громче | 11 · `jarvis_default` | `llm` |
| стоп | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| дальше | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| назад | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| пауза | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| какая температура на улице | 2 · `yandex_services` | `yandex` |
| включи звук | 2 · `yandex_services` | `yandex` |
| курс евро | 2 · `yandex_services` | `yandex` |
| пойдёт ли дождь | 2 · `yandex_services` | `yandex` |
| повтори, что сказал | 2 · `yandex_services` | `yandex` |
| засеки полминуты | 2 · `yandex_services` | `yandex` |
| пойдет ли дождь | 2 · `yandex_services` | `yandex` |
| курс юаня | 2 · `yandex_services` | `yandex` |
| засеки полчаса | 2 · `yandex_services` | `yandex` |
| какая температура сейчас | 2 · `yandex_services` | `yandex` |
| какая температура сегодня | 2 · `yandex_services` | `yandex` |
| какая температура завтра | 2 · `yandex_services` | `yandex` |
| запиши в список покупок яйца | 2 · `yandex_services` | `yandex` |
| какие пробки | 2 · `yandex_services` | `yandex` |
| список покупок | 2 · `yandex_services` | `yandex` |
| какая температура в спальне | 10 · `yandex_smart_home` | `yandex` |
| хватит тормозить, блядь | 11 · `jarvis_default` | `llm` |
| включи ди-джея | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| диджея | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи ди-джея | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| Включи ди джея | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| Включи DJ | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи ди‑джея | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| ai dj | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| dj | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| дневной плейлист | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| дневной плейлист | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи Spotify | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи спотифай | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи любимые треки | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| любимые треки | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи мои любимые треки | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи любимые | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| включи избранные песни | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| команда blend | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| команда blend | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| команда blend | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| выключи музыку | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| останови музыку | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| поставь на паузу | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| приостанови | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| стоп музыку | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| стоп spotify | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| стоп спотифай | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| останови spotify | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| выключи спотифай | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| следующий | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| переключи трек | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| переключи трек | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| пропусти | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| пропусти трек | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| скип | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| предыдущий | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| предыдущий трек | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| верни трек | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| spotify, дальше | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| назад в спотифай | 0 · `jarvis_spotify_tv_aliases` | `llm` |
| дальше в спотифае | 0 · `jarvis_spotify_tv_aliases` | `llm` |

Для №0 маркер `JARVIS_LOCAL_EXEC` направляет запрос локальному исполнителю до вызова модели. Голый «стоп» оставлен в №0. Его действие во время звонка пока не проверено. Проверки в таблице не запускают проигрыватель, будильники или таймеры.

## [Следующий шаг]

### Ручной откат только этой версии с Mac

Команда проверяет контрольную сумму копии и сверяет текущий файл с установленным кандидатом. Если конфигурация с тех пор изменилась, команда остановится до замены.

```sh
ssh -o StrictHostKeyChecking=yes -p 2222 root@192.0.2.10 'set -eu; cd /data/local/tmp/yandex-services.<id>; sha256sum -c SHA256SUMS; d=/data/quasar-bridge; cmp -s candidate.json "$d/config.json"; p=$(pidof quasar-bridge); f=$(mktemp "$d/.restore.<id>"); cp -p config.json "$f"; cmp -s config.json "$f"; mv -f "$f" "$d/config.json"; kill -HUP "$p"'
```

