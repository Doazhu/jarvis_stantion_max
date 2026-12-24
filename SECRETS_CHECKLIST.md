# Секреты и личные файлы

Ничего из этого списка в Git нет. Сохраните всё вручную на зашифрованный диск.

## На компьютере

- [ ] SSH-ключ для Станции и файл `known_hosts` с её ключом
- [ ] SSH-ключ для Termux
- [ ] `~/.android/adbkey` и `~/.android/adbkey.pub`
- [ ] рабочая папка проекта с бэкапами, отчётами, WAV и исходными инструкциями
- [ ] локальный клон `station-max` с незакоммиченными изменениями
- [ ] модели `.onnx` или ссылки и суммы из `tts-piper/README.md`
- [ ] закрытая памятка: адреса, пути бэкапов, команды отката

## На Станции

- [ ] `/data/jarvis/secrets.env`
- [ ] `/data/jarvis/router.json`, `/data/jarvis/genapi.key`
- [ ] `/data/jarvis/persona/`, `/data/jarvis/memory.jsonl`
- [ ] `/data/quasar-bridge/llm.json`, `runtime.env`, `config.json`
- [ ] каталог моста с рабочей настройкой и токеном Piper `/data/local/jarvis-tts/puriso.token`
- [ ] `/data/dropbear/` с ключами узла
- [ ] образцы wakeword

## На Redmi

- [ ] `~/.ssh/id_ha_station`, `~/.ssh/known_hosts_ha_station`
- [ ] настройки Home Assistant и его резервная копия
- [ ] `~/.jarvis-piper*/run/auth`, `voice.json`
- [ ] каталог Jarvis Control: `identity`, `peer.pem`, `credential`

## В менеджере паролей

- [ ] ключ GigaChat
- [ ] ключ API для глубокой модели
- [ ] пароль Jarvis Control
- [ ] PIN телефона, пароль Home Assistant
- [ ] вход в GitHub

## Перед каждым коммитом

```sh
JARVIS_PRIVATE_STRINGS=<файл вне Git> python3 scripts/scan.py .
git diff --cached --stat
```

В файле личных строк укажите имена, адреса, логины и серийные номера, по одному в строке. При любой строке `FOUND` коммит не отправляйте.

Если ключ попал в Git, сначала отзовите его у поставщика. Удаление файла следующим коммитом ключ не спасает.
