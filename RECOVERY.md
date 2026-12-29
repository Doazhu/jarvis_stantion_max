# Восстановление на чистой macOS

Сброс Mac не затрагивает Станцию и Redmi: службы работают между ними напрямую. Не перезагружайте устройства без нужды, пока не прочитали [аудит автозагрузки](docs/autostart-audit.md) и [план холодного старта](docs/cold-start.md).

## До сброса

Сохраните на внешний зашифрованный диск всё из [SECRETS_CHECKLIST.md](SECRETS_CHECKLIST.md). Откройте архив на другом компьютере и убедитесь, что ключи и закрытая памятка читаются. Без SSH-ключа и ключа ADB доступ к устройствам придётся настраивать заново.

## 1. Инструменты

```sh
xcode-select --install
```

Установите Go 1.27.4, JDK 17, Android Platform-Tools, Android SDK Platform 36 и Build-Tools 36.0.0. Затем:

```sh
export ANDROID_HOME="$HOME/Library/Android/sdk"
go version
adb version
```

## 2. Исходники

```sh
git clone https://github.com/Doazhu/jarvis_stantion_max.git
cd jarvis_stantion_max
python3 scripts/scan.py .
(cd router && go test ./...)
(cd control-ui/src && GOEXPERIMENT=jsonv2 go test ./...)
```

## 3. Ключи

```sh
install -d -m 700 ~/.ssh ~/.android
```

Верните SSH-ключ Станции, `known_hosts` и пару `adbkey`. Права на закрытые ключи — `0600`. Не отключайте `StrictHostKeyChecking`: сравните отпечаток с закрытой памяткой.

## 4. Проверка без изменений

Адреса возьмите из закрытой памятки или роутера. Порт беспроводной отладки смотрите на телефоне.

```sh
export JARVIS_STATION=root@<адрес Станции>
export JARVIS_REDMI_ADB=<адрес телефона>:<порт>
adb connect "$JARVIS_REDMI_ADB"
scripts/check.sh
```

Норма: маршрутизатор, Piper и `18090` отвечают `200`, Home Assistant `302`. Если всё так, устройства восстанавливать не нужно.

## 5. Сборка

```sh
export JARVIS_STATION_IP=<адрес Станции>
scripts/build-all.sh
```

Бинарники для Станции и доп. сервера — `linux/arm64`. Пробник `edge-probe-rs` собирается отдельно по его [README](edge-probe-rs/README.md). Каталоги `audio-rd`, `eval` и `tts-rs` собираемого кода не содержат: `audio-rd` — замеры и план, `eval` и `tts-rs` ещё не влиты в эту ветку.

Сумма моста обязана совпасть со значением в [bridge/README.md](bridge/README.md).

Перед установкой своих сборок верните из закрытого архива личные инструкции, псевдонимы Spotify и плейлист. Иначе вы замените рабочие тексты шаблонами.

## 6. Если перезагрузилась Станция

1. Подождите две минуты и запустите `scripts/check.sh`.
2. Штатный мост и маршрутизатор поднимутся сами. Голос будет облачным.
3. Убедитесь, что Piper отвечает на `18095`. Если канал оборван, наблюдатель на Redmi восстановит его за минуту. Если этого не произошло, выполните раздел 7.
4. Остановите штатный мост и сразу запустите мост с Piper. Ответы прервутся на несколько секунд:

   ```sh
   kill -TERM "$(pgrep -x quasar-bridge)"
   sh start-bridge.sh /data/local/jarvis-bridge
   ```

5. Если порт `8443` не открылся, верните штатный: `/odm/bin/start-quasar.sh`.

После 3 падений подряд `start-bridge.sh` сам возвращается на штатный мост. Автозапуск всех служб — [scripts/station-boot.sh](scripts/station-boot.sh), порядок и проверки в [docs/cold-start.md](docs/cold-start.md). Оба скрипта на Станции ещё не запускались. В рабочей системе каталог моста имеет другое имя, оно записано в закрытой памятке.

## 7. Если перезагрузился Redmi

1. Разблокируйте телефон PIN-кодом и подождите до двух минут. До ввода PIN не поднимется ничего: память приложений зашифрована (Direct Boot).
2. Проверьте Home Assistant на `8123` и канал `18090`.
3. Piper и канал `18095` должен поднять наблюдатель `voice-watch.py`. Проверьте `python3 control.py status` и `run/watch.log`. Автозапуск после перезагрузки ещё не проверялся.
4. Если голос не поднялся, запустите Piper и канал командами из [tts-piper/README.md](tts-piper/README.md).
5. Запустите `jarvis-control serve` на Станции, затем на телефоне.

Шаблон автозапуска всех служб телефона: [scripts/edge01-boot.sh](scripts/edge01-boot.sh) в `~/.termux/boot/`.

## 8. Полная установка с нуля

1. Закрепите адреса обоих устройств в роутере.
2. Redmi: Termux, PRoot с Ubuntu, Home Assistant, файлы из `configs/redmi/`, исключение из экономии батареи.
3. Создайте отдельный SSH-ключ для телефона и добавьте его на Станцию.
4. Piper: модели и пакеты по суммам из `tts-piper/`.
5. Станция: маршрутизатор, `secrets.env`, `router.json`, инструкции личности.
6. Мост: сначала `external_tts.enabled=false`, затем включение Piper.
7. Jarvis Control: порядок в [control-ui/README.md](control-ui/README.md).

После каждого шага запускайте `scripts/check.sh`. Для отката используйте `scripts/deploy/` и `scripts/rollback/`, реестр откатов — [docs/rollbacks.md](docs/rollbacks.md), сохранённые каталоги — на устройствах.
