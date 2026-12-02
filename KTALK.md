# olcRTC через Контур.Толк

Провайдер `ktalk` подключает оба процесса к одной комнате Толка как гостей. Используйте комнату с разрешённым гостевым доступом, без PIN и зала ожидания. Транспорт этой интеграции - `datachannel` через Colibri/SCTP.

## Установка на Linux

Установите Git. Если Go отсутствует, скрипт `install-ktalk.sh` на Linux x86-64 и ARM64 загружает официальный Go 1.26.3 по HTTPS, проверяет SHA-256 и сохраняет его в `${XDG_CACHE_HOME:-$HOME/.cache}/olcrtc-ktalk`. Для этого нужны `curl`, `tar` и `sha256sum`.

```bash
git clone https://github.com/juniperJam/olcKontur.git
cd olcKontur
bash install-ktalk.sh srv 'https://SPACE.ktalk.ru/ROOM'
"$HOME/.local/bin/olcrtc-ktalk" "${XDG_CONFIG_HOME:-$HOME/.config}/olcrtc-ktalk/srv.yaml"
```

Для Linux-клиента перенесите созданный на сервере `room.key` по защищённому каналу и передайте его путь установщику. Используйте ту же ссылку на комнату.

```bash
bash install-ktalk.sh cnc 'https://SPACE.ktalk.ru/ROOM' /path/to/room.key
"$HOME/.local/bin/olcrtc-ktalk" "${XDG_CONFIG_HOME:-$HOME/.config}/olcrtc-ktalk/cnc.yaml"
```

Клиент слушает SOCKS5 на `127.0.0.1:18808`. Проверяйте трафик на своём тестовом HTTP-сервисе. Конфигурация и ключ хранятся в отдельном каталоге `olcrtc-ktalk`.

## Автозапуск на Linux

Если сервер уже установлен, остановите запущенный вручную `srv` с помощью Ctrl+C. Под пользователем root, который выполнял установку, запустите службу без пересборки.

```bash
git pull --ff-only
bash enable-ktalk-service.sh srv
systemctl status olcrtc-ktalk-srv --no-pager
```

Для новой установки можно сразу указать `bash install-ktalk.sh --service srv 'https://SPACE.ktalk.ru/ROOM'`. Для Linux-клиента используются те же команды с режимом `cnc` и файлом общего ключа.

Служба стартует после загрузки VPS и перезапускается при выходе процесса. Штатное отключение выполняется через `systemctl disable --now olcrtc-ktalk-srv`. Журнал доступен через `journalctl -u olcrtc-ktalk-srv -f`.

Проверка разработки: штатные `srv` и `cnc` скачали файл через комнату Толка, а SHA-256 совпал с прямой загрузкой. Используйте адрес, доступный серверу. Серверный фильтр olcRTC блокирует loopback-назначения. Работа с мобильной сети при действующем белом списке остаётся непроверенной.

Для клиента на Android или другом устройстве нужен бинарник или приложение с зарегистрированным провайдером `ktalk`. Импорт URI зависит от поддержки этого провайдера в приложении.
