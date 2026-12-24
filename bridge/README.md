# Мост

Основа — [skrashevich/quasar-bridge](https://github.com/skrashevich/quasar-bridge) v0.7.2, коммит `d177823da2424b76a766e774c7d8c9e769057ec2`, лицензия Apache-2.0.

| Патч | Что меняет |
|---|---|
| `0001-station-overlay.patch` | доработки для Станции Макс из [qprots/station-max](https://github.com/qprots/station-max), MIT, плюс зависимости |
| `0002-overlay-test-compat.patch` | правки тестов под них |
| `0003-external_tts.patch` | внешний синтез по HTTP с запасным голосом Яндекса |
| `0004-long-replies.patch` | длинные ответы с буферизацией |
| `0005-replace_yandex_tts.patch` | замена голоса в ответах сервисов Яндекса |

`voice-combined.patch` объединяет `0004` и `0005`. Скрипт сборки его не использует.

## Сборка

```sh
./build.sh
```

Нужны Go 1.27.4, git и сеть. Скрипт сверяет результат с установленным мостом:

```text
ed5341350f45cdac32ed38d13ba148ad73789ffcc3e4558d3e8cdf55cd2af243
```

`QB_TEST=1 ./build.sh` дополнительно запускает тесты. `QB_UPSTREAM` задаёт зеркало исходного репозитория.

Запуск на Станции: [scripts/start-bridge.sh](../scripts/start-bridge.sh). Настройки: [configs/bridge.example.json](../configs/bridge.example.json).
