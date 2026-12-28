#!/bin/sh
# Ставит tim и обновляет его: последняя версия с GitHub, на Mac вместе с окном.
#   curl -fsSL https://raw.githubusercontent.com/TimurTurdyev/tim/main/install.sh | sh
set -eu

repo=https://github.com/TimurTurdyev/tim

die() { echo "tim: $1" >&2; exit 1; }

get() { curl -fL --retry 3 --connect-timeout 15 "$@"; }

# check <файл> <имя в релизе>: сумма из checksums.txt.
check() {
  want=$(awk -v n="$2" '$2 == n { print $1 }' "$tmp/checksums.txt")
  [ -n "$want" ] || die "в релизе нет суммы для $2, без проверки не ставлю"
  if command -v shasum >/dev/null; then got=$(shasum -a 256 "$1"); else got=$(sha256sum "$1"); fi
  [ "${got%% *}" = "$want" ] || die "сумма $2 не сошлась, ничего не поставлено"
}

# В sh функций tim из ~/.zshrc нет, поэтому это всегда файл. Обновляем тот, что стоит, а не кладем второй рядом.
cli_dir() {
  old=$(command -v tim || true)
  if [ -n "$old" ] && [ -w "$(dirname "$old")" ] && FORCE_COLOR='' CLICOLOR_FORCE='' "$old" version 2>/dev/null | grep -q '^tim .*(go'; then dirname "$old"; else echo "$HOME/.local/bin"; fi
}

# Стоящее окно обновляется на месте, как бы его ни назвали. Новое ставится в общие Программы: их и показывает Finder.
# Диск Mac не различает регистр, поэтому на месте tim.app может стоять чужая TIM.app.
window_path() {
  for app in /Applications/tim.app "$HOME/Applications/tim.app" /Applications/*.app "$HOME/Applications"/*.app; do
    if [ ! -L "$app" ] && grep -qs '<string>dev.tim.desktop</string>' "$app/Contents/Info.plist" && [ -w "$(dirname "$app")" ] && [ -w "$app" ]; then
      echo "$app"; return
    fi
  done
  for app in /Applications/tim.app "$HOME/Applications/tim.app"; do
    if [ ! -e "$app" ] && [ ! -L "$app" ] && { [ -w /Applications ] || [ "$app" != /Applications/tim.app ]; }; then echo "$app"; return; fi
  done
}

# Вопрос задается терминалу: сам скрипт приходит из трубы.
add_path() {
  case ":$PATH:" in *":$1:"*) return ;; esac
  line="export PATH=\"$1:\$PATH\""
  case "${SHELL:-}" in */zsh) rc="$HOME/.zshrc" ;; */bash) rc="$HOME/.bashrc" ;; *) rc= ;; esac
  if [ -n "$rc" ] && grep -qsF "$line" "$rc"; then echo "Папка tim уже дописана в $rc: открой новый терминал"; return; fi
  if [ -n "$rc" ] && { : >/dev/tty; } 2>/dev/null; then
    printf 'Дописать папку tim в %s, чтобы команда работала по имени? [Y/n] ' "$rc" >/dev/tty
    read -r yes </dev/tty || yes=n
    case "$yes" in ""|y|Y|д|Д|да|yes) printf '\n%s\n' "$line" >>"$rc"; echo "готово, открой новый терминал"; return ;; esac
  fi
  echo "Чтобы tim работал по имени, добавь в настройки оболочки: $line"
}

main() {
  arch=$(uname -m)
  case "$arch" in x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; *) die "процессор $arch не поддерживается" ;; esac
  case "$(uname -s)" in
    Darwin)
      major=$(sw_vers -productVersion | cut -d. -f1)
      [ "$major" -ge 13 ] || die "нужен macOS 13 или новее"
      system=darwin_all ;;
    Linux) system=linux_$arch ;;
    *) die "есть сборки только для macOS и Linux" ;;
  esac
  command -v curl >/dev/null || die "нужен curl"

  # Адрес последнего релиза заканчивается его тегом. API не спрашиваем: у него предел запросов на адрес.
  tag=$(get -sSI -o /dev/null -w '%{url_effective}' "$repo/releases/latest") || die "GitHub не ответил"
  tag=${tag##*/}
  case "$tag" in v[0-9]*) ;; *) die "релизов еще нет: $repo/releases" ;; esac
  from="$repo/releases/download/$tag"
  cli="tim_${tag#v}_$system.tar.gz"
  window="tim_window_${tag#v}_mac.tar.gz"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' INT TERM
  mkdir "$tmp/cli" "$tmp/window"
  echo "tim $tag"
  get -sS -o "$tmp/checksums.txt" "$from/checksums.txt" || die "не скачать checksums.txt"
  get -# -o "$tmp/$cli" "$from/$cli" || die "не скачать $cli"
  check "$tmp/$cli" "$cli"
  tar -xzf "$tmp/$cli" -C "$tmp/cli"
  "$tmp/cli/tim" version >/dev/null || die "новая программа не запускается, ничего не поставлено"
  if [ "$system" = darwin_all ]; then
    get -# -o "$tmp/$window" "$from/$window" || die "не скачать $window"
    check "$tmp/$window" "$window"
    tar -xzf "$tmp/$window" -C "$tmp/window"
    codesign --verify --strict "$tmp/window/tim.app" || die "окно повреждено, ничего не поставлено"
  fi

  bin=$(cli_dir)
  man="$(dirname "$bin")/share/man/man1"
  mkdir -p "$bin" "$man"
  # Копия рядом и переименование: работающий tim не ломается, а прерванная установка не оставит полфайла.
  cp "$tmp/cli/tim" "$bin/.tim.new"
  chmod 755 "$bin/.tim.new"
  mv -f "$bin/.tim.new" "$bin/tim"
  cp "$tmp"/cli/man/*.1 "$man/"
  echo "tim: $bin/tim"

  if [ "$system" = darwin_all ]; then
    app=$(window_path)
    [ -n "$app" ] || die "место tim.app в Программах занято другой программой или нет прав, окно не поставлено"
    apps=$(dirname "$app")
    mkdir -p "$apps"
    rm -rf "$apps/.tim.new" "$apps/.tim.old"
    cp -R "$tmp/window/tim.app" "$apps/.tim.new"
    if [ -d "$app" ]; then mv "$app" "$apps/.tim.old"; fi
    if ! mv "$apps/.tim.new" "$app"; then
      if [ -d "$apps/.tim.old" ]; then mv "$apps/.tim.old" "$app"; fi
      die "окно не поставить в $apps"
    fi
    rm -rf "$apps/.tim.old" || true
    echo "окно: $app"
  fi

  add_path "$bin"
  # Лишние окна от прежних установок и открытое старое. Отказ или ошибка здесь установку неудачной не делают.
  if [ "$system" = darwin_all ] && { : </dev/tty; } 2>/dev/null && "$bin/tim" self-update --help | grep -q -- --copies; then
    "$bin/tim" self-update --copies </dev/tty || true
  elif [ "$system" = darwin_all ] && pgrep -f "/tim-desktop$" >/dev/null; then
    echo "Окно открыто: новая версия будет после перезапуска. Значок tim в строке меню, \"Выйти\", и открыть снова"
  fi
  echo "Дальше: tim init - дополнение по Tab, tim - главный экран, обновить - tim self-update"
}

main "$@"
