#!/usr/bin/env bash
# Собирает THIRD-PARTY.txt: лицензии всего, что попадает в tim и окно. Их тексты обязаны идти вместе с программой.
set -euo pipefail
cd "$(dirname "$0")/.."

format='{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}'
modules=$({
  for os in darwin linux; do GOOS=$os go list -deps -f "$format" .; done
  cd desktop && go list -deps -f "$format" .
} | grep -v '^github.com/TimurTurdyev/tim|' | sort -u -t'|' -k1,1)

entry() { # <название> <папка>
  local file found=
  printf '%s\n%s\n\n' "$(printf '=%.0s' {1..78})" "$1"
  for file in "$2"/{LICENSE,LICENCE,COPYING,NOTICE}*; do
    [ -f "$file" ] || continue
    [[ $file == *NOTICE* ]] || found=1
    cat "$file"
    echo
  done
  [ -n "$found" ] || { echo "нет лицензии: $1" >&2; return 1; }
}

trap 'rm -f THIRD-PARTY.txt.new' EXIT
{
  echo "tim is built with the following third-party software."
  echo
  # У Go и библиотек golang.org/x один и тот же текст, а в папке Go из brew его может не быть.
  entry "Go standard library and runtime $(go env GOVERSION)" "$(go list -m -f '{{.Dir}}' golang.org/x/text)"
  while IFS='|' read -r path version dir; do entry "$path $version" "$dir"; done <<<"$modules"
  for dir in desktop/ui/vendor/*/; do entry "$(basename "$dir")" "${dir%/}"; done
} >THIRD-PARTY.txt.new
mv THIRD-PARTY.txt.new THIRD-PARTY.txt
