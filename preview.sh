#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")"
export KIKI_IMAGE_NAME=${KIKI_IMAGE_NAME:-localhost/kiki-editor:preview}
export KIKI_DATA=${KIKI_DATA:-$HOME/.local/share/kiki-preview}
export KIKI_NAME=${KIKI_NAME:-kiki-preview}
export KIKI_PORT=${KIKI_PORT:-8191}
export KIKI_PUBLIC_ORIGIN=https://editor.dustbox.kr
[[ $EUID != 0 && $(podman info --format '{{.Host.Security.Rootless}}') == true ]] || { echo "rootless Podman 필요" >&2; exit 1; }
[[ $KIKI_DATA == /* && $KIKI_NAME =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ && $KIKI_PORT =~ ^[1-9][0-9]{3,4}$ ]] && (( KIKI_PORT<=65535 )) || exit 2
admin=$KIKI_DATA/admin
base=(--pull=never --userns=keep-id:uid=10001,gid=10001 --user 10001:10001 --cap-drop=all --security-opt=no-new-privileges --read-only)
probe() { podman exec "$KIKI_NAME" curl --noproxy '*' -fsS --max-time 5 -H "Host: ${KIKI_PUBLIC_ORIGIN#https://}" http://127.0.0.1:8190/ >/dev/null; }
case ${1:-help} in
 check) probe ;;
 save) export KIKI_EDITOR_BUNDLE=1; exec bash podman.sh save ;;
 build|stop) exec bash podman.sh "$1" ;;
 admin)
   mkdir -p "$admin/workspaces" "$admin/.kiki-private" "$KIKI_DATA/private"
   action=${2:?add/list/disable/enable/renew/password}
   case "$action" in
     add|password) read -rs -p '비밀번호 (12바이트 이상) ' password; echo >&2 ;;
     list|disable|enable|renew|run-off) password= ;;
     *) echo "지원하지 않는 관리 명령" >&2; exit 2 ;;
   esac
   printf '%s' "$password" | podman run -i --rm --no-healthcheck --network none "${base[@]}" \
     -v "$admin:/admin:rw,z" "$KIKI_IMAGE_NAME" -shared /admin/team.accounts.json \
     -beta-admin "$action" -beta-user "${3:-}" -beta-days "${4:-7}"
   ;;
 run)
   [[ -f $admin/team.accounts.json && -d $admin/workspaces && -d $KIKI_DATA/private ]] || exit 2
   bash preview.sh admin list >/dev/null
   health=()
   if [[ ${KIKI_MANUAL_HEALTH:-0} == 1 ]]; then health+=(--no-healthcheck); fi
   podman run -d "${health[@]}" --name "$KIKI_NAME" "${base[@]}" --restart=on-failure:3 \
     --memory=1g --pids-limit=128 --env GOMAXPROCS=2 \
     -p "127.0.0.1:$KIKI_PORT:8190" -v "$admin:/admin:ro,z" \
     -v "$admin/workspaces:/admin/workspaces:rw,z" \
     -v "$KIKI_DATA/private:/admin/.kiki-private:rw,Z" \
     -e "KIKI_CONTAINER_ORIGIN=$KIKI_PUBLIC_ORIGIN" "$KIKI_IMAGE_NAME"
   for i in {1..20}; do
     if probe 2>/dev/null; then echo "백엔드 정상 · 127.0.0.1:$KIKI_PORT"; exit 0; fi
     sleep 1
   done
   echo "백엔드 시작 실패" >&2; exit 1 ;;
 *) echo "bash preview.sh {build|admin add USER [DAYS]|admin list|run|check|stop|save}" ;;
esac
