# Сборка tim

Нужны Go 1.27.5 или новее и Make. Команды запускай из корня репозитория.

```sh
make build
./tim version
```

`make install` ставит программу в `$(go env GOPATH)/bin`, а справку для man в `$(go env GOPATH)/share/man/man1`.
Если задан `GOBIN`, программа попадет туда. [Окно](guides/08-window.md) собирается отдельно командой `make app`.

## Проверки

| Команда | Что проверяет |
| --- | --- |
| `make test` | Тесты Go с детектором гонок |
| `make vet` | Ошибки, которые находит go vet |
| `make lint` | Правила golangci-lint |
| `make bench` | Время запуска с пустым конфигом |
| `make inittrace` | Время инициализации пакетов |
| `make man` | Генерация страниц справки в папке `man` |

## Выпуск с Mac

Для сборки архивов установи GoReleaser. Для публикации понадобится еще и GitHub CLI (`gh`).

Сначала выполни `make snapshot` и проверь архивы в `dist`. Имена файлов важны для `install.sh` и `tim self-update`.

Для публикации запусти `make release VERSION=v1.2.3`, подставив новый номер версии.
Команда проверяет, что HEAD совпадает с `origin/main`, создает тег и публикует архивы на GitHub.
