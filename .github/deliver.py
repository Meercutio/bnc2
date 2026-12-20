"""Доставка проверенного артефакта текущего запуска GitHub Actions."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import urllib.parse
import urllib.request

ENDPOINT = "https://mumblebee.ru/_delivery/v1"
FILES = {
    "Meercutio/bnc2": ("server",),
    "Meercutio/first-signal": ("server",),
    "Meercutio/cloudru": ("index.html", "style.css", "icon.svg"),
}


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise SystemExit("Перенаправление с авторизацией запрещено")


def payload(action):
    repo = os.environ["GITHUB_REPOSITORY"]
    sha = os.environ["GITHUB_SHA"]
    if (os.environ["GITHUB_EVENT_NAME"] != "workflow_dispatch"
            or os.environ["GITHUB_REF"] != "refs/heads/main"
            or repo not in FILES or not re.fullmatch("[0-9a-f]{40}", sha)
            or action not in ("verify", "deploy", "rollback")
            or (action != "verify" and os.environ.get("CONFIRM") != action)):
        raise SystemExit("Нужен ручной запуск из main с подтверждением операции")

    files = {}
    if action != "rollback":
        for name in FILES[repo]:
            data = (Path("delivery-artifact") / name).read_bytes()
            files[name] = base64.b64encode(data).decode("ascii")

    migrations = {}
    if repo == "Meercutio/bnc2":
        for path in Path("db/migrations").glob("*.sql"):
            migrations[path.name] = hashlib.sha256(path.read_bytes()).hexdigest()
        if not migrations:
            raise SystemExit("Миграции bnc2 не найдены")

    return {"action": action, "sha": sha, "files": files, "migrations": migrations}


def deliver(action):
    message = payload(action)
    body = json.dumps(message, sort_keys=True, separators=(",", ":")).encode()
    audience = "urn:cloudru:delivery:" + hashlib.sha256(body).hexdigest()
    url = os.environ["ACTIONS_ID_TOKEN_REQUEST_URL"]
    url += ("&" if "?" in url else "?") + urllib.parse.urlencode({"audience": audience})
    opener = urllib.request.build_opener(NoRedirect)
    request = urllib.request.Request(url, headers={
        "Authorization": "Bearer " + os.environ["ACTIONS_ID_TOKEN_REQUEST_TOKEN"],
    })
    with opener.open(request, timeout=30) as response:
        token = json.load(response)["value"]

    request = urllib.request.Request(ENDPOINT, data=body, headers={
        "Authorization": "Bearer " + token,
        "Content-Type": "application/json",
    })
    with opener.open(request, timeout=180) as response:
        result = json.load(response)
        if (response.status != 200 or result.get("status") != "ok"
                or result.get("action") != action or result.get("sha") != message["sha"]):
            raise SystemExit("Сервер не подтвердил операцию")
    print(f"Сервер подтвердил {action} для {message['sha']}")


if __name__ == "__main__":
    deliver(sys.argv[1])
