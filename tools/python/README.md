# Python test worker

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

## Shared projects and pytest

On the shared editor server, configure `KIKI_PYTHON_QUEUE` and set `"PythonSuite": true` on the relevant account's project assignment. Its `Allow` list needs `read`, `propose` and `verify`. Grant `send_to_model` for AI requests and `approve` for final saves as appropriate. Review checkpoints belong to the account and project on the server. Trial accounts and portal sessions are outside this feature's scope.

Install pytest into a separate image before launching the worker. Pin the image ID on the worker. The following example uses Python 3.12 and pytest 8.4.2.

~~~sh
podman build --pull=never -t localhost/kiki-pytest:8.4.2 -f - . <<'CONTAINERFILE'
FROM docker.io/library/python:3.12-alpine
RUN python3 -m pip install --no-cache-dir pytest==8.4.2
CONTAINERFILE
export KIKI_PYTEST_IMAGE="$(podman image inspect --format '{{.Id}}' localhost/kiki-pytest:8.4.2)"
python3 -IB tools/python/worker.py
~~~

The worker discovers selected `test_*.py` and `*_test.py` files. It supports built-in fixtures and selected `conftest.py` files. External plugin autoload and project configuration discovery are disabled. Apply a file scope before saving a review. On restore, rerun for a current result.

---

공유 서버는 프로젝트 할당에 `"PythonSuite": true`를 설정하고 `Allow`에 `read`, `propose`, `verify`를 지정하세요. 모델 전송과 승인 저장 권한은 별도로 설정합니다. pytest는 위 예처럼 검증한 이미지에 미리 설치하고 작업자에 `KIKI_PYTEST_IMAGE`로 이미지 ID를 지정하세요. 실행 중 패키지 설치나 외부 플러그인 자동 로드는 하지 않습니다. 선택 파일에 포함한 `conftest.py`와 기본 fixture를 사용할 수 있습니다. 복구한 결과는 과거 기록이며 현재 후보는 다시 검사합니다.

## beta.10 · Pinned pytest profiles and test cases

Set KIKI_PYTEST_PROFILES in both the editor and the worker to the absolute path of the same administrator-managed JSON file. Assign a named profile with "PytestProfile" on a shared project, or set KIKI_PYTEST_PROFILE for a standalone workspace. Each profile contains an Image (a 64-character, lowercase local Podman image ID) and Packages (canonical lowercase distribution names mapped to exact versions). Include every installed Python distribution, including pytest and pip if present. Build the image from an approved lock file in advance. The isolated worker checks the exact installed packages before collecting or running any test.

Use **pytest 목록 수집** (Collect pytest tests) in Web or Desktop, select individual cases and start the run. Collection imports test modules in the isolated container. Recollect when the code, files or profile changes. The comparison reports cases present in either of the two runs and marks cases absent from one run as not run. Linux ke supports the pinned runner at file scope.

## beta.10 프로젝트별 잠금과 개별 테스트

에디터와 작업자에서 `KIKI_PYTEST_PROFILES`를 동일한 관리자 전용 JSON 파일의 절대 경로로 지정하세요. Windows 에디터와 WSL 작업자는 같은 파일에 각자의 경로로 접근합니다. 프로젝트 할당에 `"PytestProfile": "team-python"`을 추가하고 기존 `PythonSuite` 설정과 권한을 사용합니다. 로컬 폴더의 에디터는 실행 환경에 `KIKI_PYTEST_PROFILE=team-python`을 지정할 수 있습니다. 프로필을 지정하지 않은 기존 설정은 `KIKI_PYTEST_IMAGE`를 계속 사용합니다.

~~~json
{
  "team-python": {
    "Image": "<rootless Podman 로컬 이미지 ID 64자리>",
    "Packages": {
      "pytest": "<고정 버전>"
    }
  }
}
~~~

`Packages`에는 pytest 외에 이미지에 설치된 Python 배포 패키지 전체를 소문자 정규화 이름과 정확한 버전으로 기재하세요. pip이 설치되어 있다면 포함합니다. 이미지 ID와 패키지 목록을 둘 다 비교하므로 예시의 생략된 항목을 채워야 합니다. 관리자가 승인한 잠금 파일에서 이미지를 미리 구축하고, 검사 작업자에게 프로젝트 후보에 없는 호스트 파일이나 자격 증명을 제공하지 마세요.

**pytest 목록 수집**은 격리 컨테이너에서 테스트 모듈을 가져옵니다. 가져오기 코드는 실행될 수 있습니다. 목록에서 확인할 사례를 고르고 **Python pytest 실행**을 선택하세요. 파일 내용, 후보 또는 프로필을 바꾼 경우 다시 수집해야 합니다. 특정 사례만 검증했다면 선택 실행으로 표시합니다. 검토 보관 후에도 선택한 사례 ID가 복구되며, 다시 수집하기 전에는 선택 실행을 할 수 없습니다.

결과에는 사용한 이미지, 프로필, 고정 의존성 및 사례별 결과가 들어갑니다. 비교 표에는 이전 실행과 현재 실행을 표시하고 한쪽에서 실행하지 않은 사례는 미실행으로 남깁니다. 프로필 파일은 버전이 지정된 제품 소스와 별도로 관리하세요.
