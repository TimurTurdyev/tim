<img src="desktop/icon/app.png" align="right" width="104" alt="Слэш, маскот tim">

# tim

**Диагностика компьютера, серверов и сайтов. Для macOS и Linux.**

В терминале или в отдельном окне `tim` показывает, кто занял порт, куда ушло место на диске и почему не открывается сайт.

[Установка](#установка) · [Команды](docs/commands.md) · [Руководства](docs/guides/README.md) · [Релизы](https://github.com/TimurTurdyev/tim/releases)

![Главный экран tim. В разделе «Машина» видны расход памяти и забытый процесс на порту.](docs/terminal.png)

В разделе «Машина» виден забытый процесс. Команда `tim ports --old` покажет,
кто его запустил, из какой папки и как давно.

## Установка

```sh
curl -fsSL https://raw.githubusercontent.com/TimurTurdyev/tim/main/install.sh | sh
```

Запусти `tim`. Конфиг для первого запуска не нужен. Нажми <kbd>/</kbd> для поиска, <kbd>Enter</kbd> для перехода в раздел или <kbd>?</kbd> для подсказки.

На macOS установщик добавит и [окно со значком в строке меню](docs/guides/08-window.md). На Linux окно можно собрать из исходников.

<details>
<summary>Установка через Go, настройка оболочки и обновление</summary>

Если нужен только терминал и уже установлен Go, можно установить `tim` так.

```sh
go install github.com/TimurTurdyev/tim@latest
```

Для автодополнения по Tab и перехода в папки с главного экрана выполни `tim init`.
Команда добавит строку в `~/.zshrc` или `~/.bashrc`. Открой новый терминал.

Обновить программу и окно можно командой `tim self-update`. Проверить настройки поможет `tim doctor`.

</details>

## С чего начать

| Задача | Команда |
| --- | --- |
| Узнать, какой проект занял порт 5173 | `tim port 5173` |
| Найти самые большие папки и кеши | `tim disk` |
| Посмотреть расход памяти по проектам | `tim top --by project` |
| Разобраться, почему сайт тормозит | `tim why example.com` |
| Проверить диск, память и службы Linux-сервера | `tim server prod` |
| Проверить маршрут перед подключением по SSH | `tim ssh prod` |

`prod` — пример имени сервера из `~/.ssh/config`. Подставь свой алиас.

## Как проверить несколько сайтов

Добавь свои домены в [конфиг](docs/config.example.toml) `~/.config/tim/config.toml`.

```toml
sites = [
  "example.com",
  "shop.example.com"
]
```

`tim check` покажет в одной таблице, какие сайты отвечают, когда истекают сертификаты и где есть ошибки в настройках почты. Добавь `--servers`, чтобы проверить и серверы из SSH-конфига.

## Подробнее

- [Первый запуск](docs/guides/01-first-run.md) и [настройка](docs/guides/02-config.md)
- [VPN и маршруты](docs/guides/03-vpn.md) и [локальные домены с HTTPS](docs/guides/04-local-https.md)
- [Проверка сайта клиента](docs/guides/05-site-check.md) и [диагностика сервера](docs/guides/06-servers.md)
- [Ежедневные проверки](docs/guides/07-daily.md) и [свои отчеты в окне](docs/guides/08-window.md)
- [Справочник команд](docs/commands.md) и [сборка из исходников](docs/development.md)

В терминале `tim --help` покажет все команды, а `tim disk --help` — примеры для одной из них.

## Лицензия

Copyright (c) 2024-2026 Timur Turdyev. [GNU GPL версии 3](LICENSE) (`GPL-3.0-only`).

Исходники выпущенных версий доступны по тегам на [странице релизов](https://github.com/TimurTurdyev/tim/releases).
Лицензии библиотек и иконок приложены к архивам в файле `THIRD-PARTY.txt`.
