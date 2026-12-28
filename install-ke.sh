#!/bin/sh
set -eu

action=${1:-}
binary=${2:-}
destination=${3:-"$HOME/.local/bin"}
case "$action" in
  install|update) test -n "$binary" && test -f "$binary" && test -f "$binary.sha256" ;;
  rollback) ;;
  *) echo "Usage: sh install-ke.sh install|update BINARY [BIN_DIR] or rollback '' [BIN_DIR]" >&2; exit 2 ;;
esac
umask 077
mkdir -p "$destination"
destination=$(cd "$destination" && pwd -P)
exec 9>"$destination/.ke-install.lock"
flock -n 9 || { echo "Another ke installation is in progress" >&2; exit 1; }
work=$(mktemp -d "$destination/.ke-install.XXXXXXXX")
trap 'rm -f "$work/ke" "$work/previous" "$work/previous.sha256"; rmdir "$work"' EXIT
current="$destination/ke"
backup="$destination/ke.previous"
if [ "$action" = install ]; then
  test ! -e "$current" && test ! -L "$current" || { echo "ke already exists; use update" >&2; exit 1; }
else
  test -f "$current" && test ! -L "$current" || { echo "No installed regular ke file" >&2; exit 1; }
fi
if [ "$action" = rollback ]; then
  test -f "$backup" && test ! -L "$backup" || { echo "No rollback version" >&2; exit 1; }
  test -f "$backup.sha256" && test ! -L "$backup.sha256" || exit 1
  expected=$(tr -d '\r\n' < "$backup.sha256")
  cp "$backup" "$work/ke"
else
  expected=$(tr -d '\r\n' < "$binary.sha256")
  cp "$binary" "$work/ke"
fi
case "$expected" in *[!0-9a-fA-F]*|'') echo "Invalid SHA-256" >&2; exit 1;; esac
test "${#expected}" -eq 64 || exit 1
printf '%s  %s\n' "$expected" "$work/ke" | sha256sum -c -
chmod 700 "$work/ke"
"$work/ke" -version
if [ "$action" != install ]; then
  cp -p "$current" "$work/previous"
  sha256sum "$work/previous" | cut -d ' ' -f 1 > "$work/previous.sha256"
  mv -f "$work/previous" "$backup"
  mv -f "$work/previous.sha256" "$backup.sha256"
fi
mv -f "$work/ke" "$current"
sha256sum "$current"
