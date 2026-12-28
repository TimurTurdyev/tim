#!/usr/bin/env bash
# Выпуск с этого Mac: tools/release.sh v1.2.3 [--without-ci]. До последнего шага наружу ничего не уходит.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "$*" >&2; exit 1; }
tag=${1:-}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "нужна версия: tools/release.sh v1.2.3"
[ "$(uname -s)" = Darwin ] || die "окно собирается только на Mac"
for need in goreleaser gh go; do command -v "$need" >/dev/null || die "нужен $need"; done

[ -z "$(git status --porcelain)" ] || die "в рабочей копии есть незаписанное"
git fetch -q origin main --tags
head=$(git rev-parse HEAD)
[ "$head" = "$(git rev-parse origin/main)" ] || die "выпускается только то, что уже в main на GitHub"
! git rev-parse -q --verify "refs/tags/$tag" >/dev/null || die "тег $tag уже есть"
if [ "${2:-}" != --without-ci ]; then
  state=$(gh run list --workflow test.yml --commit "$head" --limit 1 --json conclusion --jq '.[0].conclusion // ""')
  [ "$state" = success ] || die "проверка на GitHub: ${state:-еще не кончилась}. Если дело не в коде, а в самом GitHub - добавь --without-ci"
fi

tmp=$(mktemp -d)
# goreleaser берет версию из тега, поэтому он нужен до сборки. Не вышло - убираем, на GitHub его еще нет.
trap 'rm -rf "$tmp"; [ -n "${sent:-}" ] || git tag -d "$tag" >/dev/null 2>&1 || true' EXIT
git tag -a "$tag" -m "tim ${tag#v}"

vuln() { go run golang.org/x/vuln/cmd/govulncheck@latest ./...; }
vuln >"$tmp/vuln.log" 2>&1 & cli=$!
(cd desktop && vuln) >"$tmp/vuln-window.log" 2>&1 & window=$!
wait "$cli" || { cat "$tmp/vuln.log"; die "govulncheck: tim"; }
wait "$window" || { cat "$tmp/vuln-window.log"; die "govulncheck: окно"; }
go vet ./...
goreleaser release --clean --skip=publish

files=(dist/*.tar.gz desktop/build/release/*.tar.gz)
[ "${#files[@]}" = 4 ] || die "архивов ${#files[@]}, а должно быть 4"
for file in "${files[@]}"; do
  name=$(basename "$file")
  mkdir "$tmp/$name"
  tar -xzf "$file" -C "$tmp/$name"
  for text in LICENSE NOTICE THIRD-PARTY.txt; do
    [ -n "$(find "$tmp/$name" -name "$text" -size +0)" ] || die "$name: нет $text"
  done
  ! grep -rqaF "$HOME/" "$tmp/$name" || die "$name: внутри пути этого Mac"
  grep -qF "$(shasum -a 256 "$file" | cut -d' ' -f1)  $name" dist/checksums.txt || die "$name: сумма не та"
done
said=$("$tmp/tim_${tag#v}_darwin_all.tar.gz/tim" --version)
[[ $said == "tim $tag "* ]] || die "программа называет себя: $said"
codesign --verify --strict "$tmp/tim_window_${tag#v}_mac.tar.gz/tim.app"

sent=1
git push origin "refs/tags/$tag"
gh release create "$tag" --verify-tag --title "$tag" --notes-file dist/CHANGELOG.md "${files[@]}" dist/checksums.txt
