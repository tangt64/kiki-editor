# Python unittest worker

Run this companion process as an unprivileged user on Linux or WSL with rootless Podman and Python 3.12 or later. Use a private queue directory reachable from the editor. The editor must be started with `-tools` and the same queue in `KIKI_PYTHON_QUEUE`. For Windows with WSL, set the variable to the Windows absolute path in PowerShell and the equivalent Linux path for the worker.

~~~sh
podman pull docker.io/library/python:3.12-alpine
mkdir -m 700 "$PWD/kiki-test-queue"
export KIKI_PYTHON_QUEUE="$PWD/kiki-test-queue"
export KIKI_PYTHON_IMAGE="$(podman image inspect --format '{{.Id}}' docker.io/library/python:3.12-alpine)"
python3 -IB tools/python/worker.py
~~~

Run the editor in another terminal with the queue environment variable set, then run the suite from the pending review. Use a project outside the queue directory. The worker uses network-disabled containers with a read-only root and a small temporary filesystem for the selected modules. Tests use the standard library and explicitly selected files. Stop the worker with Ctrl+C when done. Limit access to the queue directory because each request briefly contains the selected Python source.

---

Linux 또는 WSL에서 일반 사용자로 rootless Podman과 Python 3.12 이상을 준비한 뒤 위 명령을 실행하세요. 에디터는 다른 터미널에서 `-tools`로 열고 `KIKI_PYTHON_QUEUE`에 같은 큐의 절대 경로를 지정합니다. Windows와 WSL의 경로 표기만 다릅니다. 큐를 프로젝트 안에 두지 마세요. 작업자는 네트워크를 차단한 컨테이너의 임시 파일시스템에서 선택한 모듈과 표준 라이브러리로 테스트를 실행합니다. 큐에는 선택한 코드가 잠시 저장되므로 접근 권한을 제한하세요.
