#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")"
export KIKI_DATA=${KIKI_DATA:-$HOME/.local/share/kiki-dustbox}
export KIKI_IMAGE_NAME=${KIKI_IMAGE_NAME:-localhost/kiki-editor:dustbox}
export KIKI_NAME=${KIKI_NAME:-kiki-dustbox}
quota=${KIKI_BETA_STORAGE_MIB:-64}
cpu=${KIKI_CPU:-0}
front=${KIKI_FRONT:-dustbox-kr-frontend}
port=${KIKI_PORT:-3191}
relay=$KIKI_NAME-relay
sock=$KIKI_DATA/socket
[[ $EUID != 0 && $(podman info --format '{{.Host.Security.Rootless}}') == true ]]
[[ $KIKI_DATA == /* && $KIKI_NAME =~ ^[a-zA-Z0-9_-]+$ && $cpu =~ ^[0-9]+$ ]]
[[ $quota =~ ^[1-9][0-9]*$ && $port =~ ^[1-9][0-9]{3,4}$ ]] && ((quota<=1024 && port<=65535)) || exit 2
common=(--pull=never --cap-drop=all --security-opt=no-new-privileges --read-only --no-healthcheck --log-opt=max-size=5mb)
probe() {
 podman exec "$KIKI_NAME" curl --unix-socket /run/kiki/editor.sock --noproxy '*' -fsS --max-time 4 http://editor.dustbox.kr/ >/dev/null
}
case ${1:-help} in
 admin-key)
   dir=$KIKI_DATA/admin
   test -d "$dir"
   key=$(openssl rand -hex 32)
   digest=$(printf '%s' "$key" | sha256sum)
   tmp=$(mktemp "$dir/.dashboard.XXXXXXXX")
   printf '%s %s\n' "$(($(date +%s)+900))" "${digest%% *}" > "$tmp"
   mv -fT "$tmp" "$dir/.dashboard"
   printf '%s\n' "$key" ;;
 revoke-key) rm -f -- "$KIKI_DATA/admin/.dashboard" ;;
 admin) exec bash preview.sh "$@" ;;
 check) probe; podman exec "$relay" nginx -t -c /run/kiki/relay.conf ;;
 stop) podman rm -f --ignore "$relay" "$KIKI_NAME" ;;
 supervise)
   bash dustbox.sh run
   while sleep 20; do
     if ! probe || ! podman exec "$relay" nginx -t -q -c /run/kiki/relay.conf; then
       bash dustbox.sh stop
       exit 1
     fi
   done ;;
 run)
   trials=()
   if [[ ${KIKI_TRIALS:-0} == 1 ]]; then
     trials=(--tmpfs /trials:rw,noexec,nosuid,nodev,size=64m,mode=1777 --env KIKI_TRIAL_DIR=/trials)
   fi
   bash preview.sh admin list >/dev/null
   mkdir -p "$sock"
   [[ ! -L $sock && -O $sock && -d $KIKI_DATA/private && -d $KIKI_DATA/admin/workspaces ]]
   if podman container exists "$KIKI_NAME" || podman container exists "$relay"; then echo "이미 존재하는 컨테이너" >&2; exit 1; fi
   if [[ -S $sock/editor.sock ]]; then unlink "$sock/editor.sock"; fi
   trap 'podman rm -f --ignore "$relay" "$KIKI_NAME" >/dev/null' ERR
   podman run -d --name "$KIKI_NAME" "${common[@]}" --network none \
     --userns=keep-id:uid=10001,gid=10001 --user 10001:10001 \
     --memory=1g --memory-swap=1g --pids-limit=128 --env GOMAXPROCS=1 \
     --env KIKI_CONTAINER_ORIGIN=https://editor.dustbox.kr --env KIKI_EDITOR_SOCKET=/run/kiki/editor.sock \
     --env KIKI_BETA_STORAGE_MIB="$quota" \
     "${trials[@]}" \
     -v "$sock:/run/kiki:rw,z" -v "$KIKI_DATA/admin:/admin:ro,z" \
     -v "$KIKI_DATA/admin/workspaces:/admin/workspaces:rw,z" \
     -v "$KIKI_DATA/private:/admin/.kiki-private:rw,Z" \
     --entrypoint /usr/bin/taskset "$KIKI_IMAGE_NAME" -c "$cpu" /usr/local/bin/kiki -shared /admin/team.accounts.json -port 8190
   for i in {1..15}; do if probe 2>/dev/null; then break; fi; sleep 1; done
   probe
   printf 'pid /tmp/nginx.pid;
events {worker_connections 256;}
http {
 access_log off;
 client_body_temp_path /tmp/body;
 proxy_temp_path /tmp/proxy;
 fastcgi_temp_path /tmp/fastcgi;
 uwsgi_temp_path /tmp/uwsgi;
 scgi_temp_path /tmp/scgi;
 server {
  listen 127.0.0.1:%s;
  client_max_body_size 8m;
  location / {
   proxy_set_header Host editor.dustbox.kr;
   proxy_set_header Cookie "";
   proxy_set_header Authorization "";
   proxy_buffering off;
   proxy_pass http://unix:/run/kiki/editor.sock:;
  }
 }
}
' "$port" > "$sock/relay.conf"
   relay_options=(--network "container:$front" --userns=keep-id:uid=101,gid=101)
   if [[ $front == local-test ]]; then
     relay_options=(--network host --userns=keep-id:uid=101,gid=101)
   elif [[ -n $(podman inspect "$front" --format '{{.Pod}}') ]]; then
     ns=$(podman inspect "$front" --format '{{.NetworkSettings.SandboxKey}}')
     [[ $ns == "/run/user/$UID/netns/"* && -e $ns ]] || { echo "Nginx 네트워크를 확인하세요" >&2; false; }
     relay_options=(--network "ns:$ns")
     podman unshare setfacl -m u:101:rx "$sock"
     podman unshare setfacl -m u:101:rw "$sock/editor.sock"
     podman unshare setfacl -m u:101:r "$sock/relay.conf"
   fi
   podman run -d --name "$relay" "${common[@]}" "${relay_options[@]}" \
     --memory=96m --pids-limit=24 --user 101:101 \
     -v "$sock:/run/kiki:ro,z" --tmpfs /tmp:rw,size=24m,mode=1777 \
     --entrypoint nginx "${KIKI_RELAY_IMAGE:-docker.io/nginxinc/nginx-unprivileged:stable-alpine}" -c /run/kiki/relay.conf -g 'daemon off;'
   podman exec "$relay" nginx -t -c /run/kiki/relay.conf
   trap - ERR ;;
 *) echo 'bash dustbox.sh {admin|run|check|stop}' ;;
esac
