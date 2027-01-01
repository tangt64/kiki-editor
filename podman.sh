#!/usr/bin/env bash
set -euo pipefail
umask 077
root=$(cd -- "$(dirname -- "$0")" && pwd -P)
image=${KIKI_IMAGE_NAME:-localhost/kiki-editor:1.2.0-beta.10}
name=${KIKI_NAME:-kiki-editor}
port=${KIKI_PORT:-8190}
origin=${KIKI_PUBLIC_ORIGIN:-http://127.0.0.1:$port}
data=${KIKI_DATA:-$HOME/.local/share/kiki-editor}
config=$data/admin/team.accounts.json
fail() { echo "$*" >&2; exit 1; }
command -v podman >/dev/null || fail "Podman이 필요합니다."
[[ $name =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ ]] || fail "컨테이너 이름을 확인하세요."
case ${1:-help} in
  build)
    podman build --format docker --layers --file "$root/Containerfile" --tag "$image" "$root"
    podman run --rm --network none --no-healthcheck --pull=never "$image" -version || fail "버전 검사 실패"
    ;;
  init)
    [[ ! -e $config ]] || fail "기존 설정을 유지합니다. $config"
    mkdir -p "$data/admin/.kiki-private" "$data/private" "$data/projects/demo"
    read -r -s -p 'demo 계정 암호 (12바이트 이상): ' password
    echo >&2
    hash=$(printf '%s' "$password" | podman run -i --rm --network none --pull=never "$image" -password-hash)
    unset password
    [[ $hash =~ ^[A-Z2-7]+\.[0-9a-f]{64}$ ]] || fail "암호 해시 생성 실패"
    set -C
    cat > "$config" <<EOF
{
  "Minutes": 30,
  "Accounts": {
    "demo": {
      "Hash": "$hash",
      "Projects": {
        "demo": {
          "Root": "/projects/demo",
          "Resource": "demo-01",
          "Workspace": "demo",
          "Allow": ["read", "propose", "approve"]
        }
      }
    }
  }
}
EOF
    if [[ ! -e $data/projects/demo/example.txt ]]; then
      printf 'Hello KIKI\n' > "$data/projects/demo/example.txt"
    fi
    echo "계정 demo · 프로젝트 demo · 설정 $config"
    ;;
  run)
    [[ $EUID != 0 ]] || fail "일반 사용자로 rootless Podman을 실행하세요."
    [[ $port =~ ^[1-9][0-9]{0,4}$ ]] && ((port<=65535)) || fail "포트를 확인하세요."
    [[ $data == /* && -f $config && -d $data/private && -d $data/projects ]] || fail "절대 경로 KIKI_DATA와 init 결과를 확인하세요."
    args=()
    if [[ -f $data/model.env ]]; then args+=(--env-file "$data/model.env"); fi
    if [[ -n ${KIKI_MODEL_SECRET:-} ]]; then args+=(--secret "$KIKI_MODEL_SECRET,type=env,target=KIKI_KEY"); fi
    podman run -d --name "$name" --pull=never --restart=on-failure:3 \
      --userns=keep-id:uid=10001,gid=10001 --user 10001:10001 \
      --cap-drop=all --security-opt=no-new-privileges --read-only \
      -p "127.0.0.1:$port:8190" \
      -v "$data/admin:/admin:ro,Z" \
      -v "$data/private:/admin/.kiki-private:rw,Z" \
      -v "$data/projects:/projects:rw,Z" \
      "${args[@]}" -e "KIKI_CONTAINER_ORIGIN=$origin" "$image"
    for i in {1..20}; do
      if podman healthcheck run "$name" >/dev/null 2>&1; then
        echo "KIKI Editor · $origin/"
        exit 0
      fi
      sleep 1
    done
    fail "시작 확인 실패. podman logs $name 명령으로 확인하세요."
    ;;
  check) podman healthcheck run "$name" ;;
  stop) podman stop "$name" && podman rm "$name" ;;
  save)
    mkdir -p "$root/dist"
    out=$root/dist/kiki-editor-$(podman image inspect --format '{{.Id}}' "$image" | cut -c1-12).tar
    tmp=$(mktemp "$root/dist/.kiki-save.XXXXXXXX")
    trap 'rm -f -- "$tmp"' EXIT
    podman save --format docker-archive "$image" > "$tmp"
    mv -f -- "$tmp" "$out"
    trap - EXIT
    (cd "$root/dist" && sha256sum "$(basename "$out")" > "$(basename "$out").sha256")
    bundle="${out%.tar}-bundle.tar.gz"
    if [[ ${KIKI_EDITOR_BUNDLE:-0} == 1 ]]; then bundle="${out%.tar}-editor.dustbox.kr-bundle.tar.gz"; fi
    tar -czf "$bundle" -C "$root/dist" "$(basename "$out")" "$(basename "$out").sha256" \
      -C "$root" podman.sh podman_test.py PODMAN.md preview.sh preview.nginx.conf preview_test.py PREVIEW.md
    (cd "$root/dist" && sha256sum "$(basename "$bundle")" > "$(basename "$bundle").sha256")
    echo "$bundle"
    ;;
  *) echo "bash podman.sh {build|init|run|check|stop|save}" ;;
esac
