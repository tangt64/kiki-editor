#!/usr/bin/env bash
set -euo pipefail
umask 077
action=${1:-install}
prefix=${2:-"$HOME/.local"}
case "$action" in install|update|rollback) ;; *) echo "Usage: $0 install|update|rollback [prefix]" >&2; exit 2;; esac
if [[ ! "$prefix" =~ ^/[[:alnum:]/_.\ -]*$ ]]; then
  echo "Use an absolute prefix without shell metacharacters." >&2
  exit 2
fi
source_dir=$(cd -- "$(dirname -- "$0")" && pwd)
store="$prefix/lib/kiki-editor"
bin="$prefix/bin/kiki-desktop"
menu="$prefix/share/applications"
install -d -- "$store" "$prefix/bin" "$menu"
exec 9>"$store/.install.lock"
flock -x 9
work=$(mktemp -d "$store/.stage.XXXXXXXX")
cleanup() {
  rm -f -- "$work/current" "$work/previous" "$work/bin" "$work/launcher" "$work/kiki-desktop" "$work/kiki-webview" "$work/SHA256SUMS"
  rmdir -- "$work"
}
trap cleanup EXIT

valid_release() {
  [[ "$1" =~ ^release\.[a-zA-Z0-9]+$ ]] && [[ -d "$store/$1" && ! -L "$store/$1" ]]
}
check_payload() {
  local dir=$1
  for file in kiki-desktop kiki-webview SHA256SUMS; do
    test -f "$dir/$file" && test ! -L "$dir/$file" || return 1
  done
  (cd -- "$dir" && sha256sum --check --strict SHA256SUMS)
}
current=$(readlink -- "$store/current" || true)
if [[ -e "$bin" || -L "$bin" ]]; then
  [[ "$(readlink -- "$bin" || true)" == "$store/current/kiki-desktop" ]] || { echo 'Existing launcher belongs to another installation.' >&2; exit 1; }
fi
if [[ "$action" == install ]]; then
  [[ ! -e "$store/current" && ! -L "$store/current" ]] || { echo 'Use update.' >&2; exit 1; }
else
  valid_release "$current" || { echo 'Install first.' >&2; exit 1; }
fi
if [[ "$action" == rollback ]]; then
  next=$(readlink -- "$store/previous" || true)
  valid_release "$next" && check_payload "$store/$next" || { echo 'No verified rollback version.' >&2; exit 1; }
else
  check_payload "$source_dir"
  installed=$(mktemp -d "$store/release.XXXXXXXX")
  next=${installed##*/}
  install -m 755 -- "$source_dir/kiki-desktop" "$source_dir/kiki-webview" "$work"
  install -m 644 -- "$source_dir/SHA256SUMS" "$work/SHA256SUMS"
  check_payload "$work"
  mv -- "$work/kiki-desktop" "$work/kiki-webview" "$work/SHA256SUMS" "$installed/"
fi
if [[ -n "$current" ]]; then
  ln -s -- "$current" "$work/previous"
  mv -Tf -- "$work/previous" "$store/previous"
fi
ln -s -- "$next" "$work/current"
mv -Tf -- "$work/current" "$store/current"
ln -s -- "$store/current/kiki-desktop" "$work/bin"
mv -Tf -- "$work/bin" "$bin"
cat > "$work/launcher" <<DESKTOP
[Desktop Entry]
Type=Application
Name=KIKI Editor (Beta)
Exec="$bin" -desktop %f
Terminal=false
Categories=Development;TextEditor;
DESKTOP
mv -Tf -- "$work/launcher" "$menu/kiki-editor.desktop"
printf 'KIKI Editor %s OK: %s\n' "$action" "$bin"
