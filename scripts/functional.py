"""Public HTTP regression scenarios for a disposable PinPals stack."""
from datetime import datetime
import http.cookiejar
import json
import os
import pathlib
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

ORIGIN = os.environ.get("TEST_ORIGIN", "http://127.0.0.1")
PFX = "/api/v1"


class Browser:
    def __init__(self):
        self.jar = http.cookiejar.CookieJar()
        self.http = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))

    def call(self, method, path, status, data=None, csrf=True):
        headers = {}
        if csrf and method in ("POST", "PATCH", "DELETE"):
            token = next((cookie.value for cookie in self.jar if cookie.name == "csrf_token"), None)
            if token:
                headers["X-CSRF-Token"] = token
        if data is not None:
            if isinstance(data, tuple):
                data, headers["Content-Type"] = data
            else:
                data = json.dumps(data).encode()
                headers["Content-Type"] = "application/json"
        request = urllib.request.Request(ORIGIN + path, data=data, headers=headers, method=method)
        try:
            response = self.http.open(request, timeout=60)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            payload = response.read()
            if response.status != status:
                raise AssertionError(f"{method} {path}: expected {status}, got {response.status}: {payload[:800]!r}")
            if response.headers.get_content_type() == "application/json" and payload:
                return json.loads(payload)
            return payload


def user(client, prefix):
    username = prefix + uuid.uuid4().hex[:8]
    password = "LocalIntegrationPassword2026"
    body = {"user_tag": username, "name": username, "birth_date": "2000-01-02T00:00:00Z", "password": password}
    registered = client.call("POST", PFX + "/auth/register", 201, body)
    client.call("POST", PFX + "/auth/register", 409, body)
    client.call("POST", PFX + "/auth/login", 401, {"user_tag": username, "password": "WrongPassword"})
    auth = client.call("POST", PFX + "/auth/login", 200, {"user_tag": username, "password": password})
    assert registered["user_id"] == auth["user"]["user_id"]
    return registered["user_id"], username


def upload(fields, filename):
    boundary = uuid.uuid4().hex
    parts = []
    for key, value in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
    if filename:
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="image"; filename="{filename.name}"\r\nContent-Type: image/jpeg\r\n\r\n'.encode())
        parts.extend((filename.read_bytes(), b"\r\n"))
    parts.append(f"--{boundary}--\r\n".encode())
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


def wait():
    deadline = time.monotonic() + 40
    while True:
        try:
            Browser().call("GET", "/healthz", 200)
            return
        except (urllib.error.URLError, AssertionError):
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.5)


def verify():
    anonymous = Browser()
    owner = Browser()
    visitor = Browser()
    wait()
    suffix = uuid.uuid4().hex[:6]
    owner_id, owner_tag = user(owner, "owner")
    visitor_id, _ = user(visitor, "visitor")
    if os.environ.get("TEST_ADMIN_PASSWORD"):
        admin = Browser()
        admin.call("POST", PFX + "/auth/login", 200, {"user_tag": "admin", "password": os.environ["TEST_ADMIN_PASSWORD"]})
        assert admin.call("GET", PFX + "/festivals/me", 200)["is_admin"]
    anonymous.call("GET", PFX + "/users/me", 401)
    owner.call("GET", PFX + "/users/me", 200)
    owner.call("PATCH", PFX + "/users/me", 403, {"description": "blocked"}, csrf=False)
    owner.call("PATCH", PFX + "/users/me", 200, {"description": "Proof"})
    owner.call("PATCH", PFX + "/users/me", 200, {"description": None})
    owner.call("PATCH", PFX + "/users/me", 400, {"unknown": "ignored?"})
    anonymous.call("GET", PFX + f"/users/{owner_id}", 200)
    assert visitor.call("GET", PFX + f"/users/search?q={owner_tag}", 200)["users"]
    visitor.call("POST", PFX + f"/users/{owner_id}/subscription", 204)

    subscriptions = PFX + "/users/me/subscriptions"
    anonymous.call("GET", subscriptions, 401)
    visitor.call("POST", subscriptions, 405)
    for invalid in ("limit=0", "limit=101", "offset=-1", "offset=2147483648", "limit=abc"):
        visitor.call("GET", subscriptions + "?" + invalid, 400)
    assert owner.call("GET", subscriptions, 200)["users"] == []
    page = visitor.call("GET", subscriptions + "?limit=1&offset=0", 200)["users"]
    assert page == [{"user_id": owner_id, "user_tag": owner_tag, "avatar_url": None}]
    assert visitor.call("GET", subscriptions + "?offset=1", 200)["users"] == []

    def search_ids(client, resource, query):
        url = PFX + "/" + resource + "s/search?" + urllib.parse.urlencode({"q": query})
        return {row[resource + "_id"] for row in client.call("GET", url, 200)[resource + "s"]}

    filename = pathlib.Path("templates/pin1.jpg")
    pin = owner.call("POST", PFX + "/pins", 201, upload({"name": "Integration" + suffix, "tags": '["travel"]'}, filename))
    pin_id = pin["pin_id"]
    pin_endpoint = PFX + f"/pins/{pin_id}"
    assert not anonymous.call("GET", pin_endpoint + "/festivals", 200)["participating"]
    image_path = urllib.parse.urlsplit(pin["image_url"]).path
    assert anonymous.call("GET", image_path, 200) == filename.read_bytes()
    anonymous.call("HEAD", image_path, 200)
    anonymous.call("GET", "/images/invalid.txt", 400)
    assert anonymous.call("GET", pin_endpoint, 200)["pin_id"] == pin_id
    owner.call("PATCH", pin_endpoint, 200, {"name": "Букетик", "description": "Волшебные ромашки"})
    for query in ("Бук", "кЕт", "ромашка", '"волшебные ромашки"', "роза OR ромашки"):
        assert pin_id in search_ids(anonymous, "pin", query), query
    assert pin_id not in search_ids(anonymous, "pin", "букетик -ромашки")
    owner.call("PATCH", pin_endpoint, 200, {"name": "Integration" + suffix})
    owner.call("PATCH", pin_endpoint, 200, {"description": "new description"})
    assert pin_id not in search_ids(anonymous, "pin", "ромашки")
    assert not owner.call("PATCH", pin_endpoint, 200, {"description": None}).get("description")
    visitor.call("PATCH", pin_endpoint, 403, {"name": "Unauthorized"})
    anonymous.call("POST", PFX + "/pins/search", 200, {"limit": 1})
    anonymous.call("GET", PFX + f"/pins/search?q=Integration{suffix}", 200)
    assert visitor.call("POST", pin_endpoint + "/like", 200)["liked_by_me"]
    assert owner.call("GET", pin_endpoint + "/likes", 200)["likes_count"] >= 1

    desk = owner.call("POST", PFX + "/desks", 201, {"name": "Board" + suffix, "entry_status": 0})
    desk_id = desk["desk_id"]
    board = PFX + f"/desks/{desk_id}"
    owner.call("POST", board + f"/pins/{pin_id}", 204)
    assert anonymous.call("GET", board, 200)["pins"]
    assert anonymous.call("GET", board + "/pins/preview", 200)["pins"]
    owner.call("GET", PFX + "/desks/me", 200)
    anonymous.call("GET", PFX + f"/users/{owner_id}/desks", 200)
    anonymous.call("GET", PFX + f"/desks/search?q=Board{suffix}", 200)
    private = owner.call("POST", PFX + "/desks", 201,
                         {"name": "Букетик", "description": "Ромашки", "entry_status": 2})
    for query in ("Бук", "ромашка"):
        assert private["desk_id"] in search_ids(owner, "desk", query)
        assert private["desk_id"] not in search_ids(visitor, "desk", query)
        assert private["desk_id"] not in search_ids(anonymous, "desk", query)
    owner.call("DELETE", PFX + f"/desks/{private['desk_id']}", 204)
    assert private["desk_id"] not in search_ids(owner, "desk", "Бук")
    all_shares = PFX + "/social/shares"
    anonymous.call("GET", all_shares, 401)
    share = visitor.call("POST", all_shares, 201, {"resource_type": "pin", "resource_id": pin_id, "expires_in_hours": 1})
    token = share["url"].rsplit("/", 1)[1]
    assert anonymous.call("GET", f"{all_shares}/{token}", 200)["owner_id"] == owner_id
    assert "url" not in visitor.call("GET", all_shares, 200)["items"][0]
    owner.call("DELETE", f"{all_shares}/{share['id']}", 404)
    visitor.call("DELETE", f"{all_shares}/{share['id']}", 204)
    anonymous.call("GET", f"{all_shares}/{token}", 404)
    board_share = owner.call("POST", all_shares, 201, {"resource_type": "desk", "resource_id": desk_id})
    board_token = board_share["url"].rsplit("/", 1)[1]
    assert anonymous.call("GET", f"{all_shares}/{board_token}", 200)["resource_id"] == desk_id
    owner.call("PATCH", board, 200, {"entry_status": 2})
    anonymous.call("GET", f"{all_shares}/{board_token}", 404)
    owner.call("POST", all_shares, 404, {"resource_type": "desk", "resource_id": desk_id})
    owner.call("PATCH", board, 200, {"entry_status": 0})

    comments = PFX + f"/social/pins/{pin_id}/comments"
    assert anonymous.call("GET", comments, 200)["items"] == []
    anonymous.call("POST", comments, 401, {"body": "anonymous"})
    visitor.call("POST", comments, 403, {"body": "missing csrf"}, csrf=False)
    visitor.call("POST", comments, 400, {"body": "hello", "actor": 999})
    visitor.call("POST", comments, 400, {"body": "    "})
    first = visitor.call("POST", comments, 201, {"body": "Привет"})
    second = owner.call("POST", comments, 201, {"body": "Ответ"})
    first_location = PFX + f"/social/comments/{first['id']}"
    page = anonymous.call("GET", comments + "?limit=1", 200)
    assert page["items"][0]["id"] == second["id"] and page["next_before_id"] == second["id"]
    page2 = anonymous.call("GET", comments + f"?before_id={page['next_before_id']}", 200)
    assert page2["items"][0]["id"] == first["id"]
    owner.call("PATCH", first_location, 404, {"body": "cannot edit"})
    assert visitor.call("PATCH", first_location, 200, {"body": "Изменено"})["body"] == "Изменено"
    notifications = PFX + "/notifications"
    notice_items = owner.call("GET", notifications, 200)["items"]
    assert {item["type"] for item in notice_items} >= {"pin_comment", "pin_like", "follow"}
    notice = next(item for item in notice_items if item["type"] == "pin_comment")
    assert notice["comment_id"] == first["id"]
    assert next(item for item in notice_items if item["type"] == "follow")["resource_id"] == visitor_id
    read = f"{notifications}/{notice['id']}/read"
    visitor.call("PATCH", read, 404)
    owner.call("PATCH", read, 204)
    owner.call("PATCH", read, 204)
    assert owner.call("GET", notifications + "/unread-count", 200)["count"] >= 2
    actions = {"pin_like": pin_endpoint + "/like", "follow": PFX + f"/users/{owner_id}/subscription"}
    for kind, path in actions.items():
        original = next(item for item in notice_items if item["type"] == kind)
        status = 200 if kind == "pin_like" else 204
        before = owner.call("GET", notifications + "/unread-count", 200)["count"]
        visitor.call("DELETE", path, status)
        assert not any(n["type"] == kind for n in owner.call("GET", notifications, 200)["items"])
        assert owner.call("GET", notifications + "/unread-count", 200)["count"] == before - 1
        owner.call("PATCH", f"{notifications}/{original['id']}/read", 404)
        visitor.call("POST", path, status)
        restored = [n for n in owner.call("GET", notifications, 200)["items"] if n["type"] == kind]
        assert len(restored) == 1 and restored[0]["id"] == original["id"] and restored[0]["read_at"]
        assert datetime.fromisoformat(restored[0]["created_at"].replace("Z", "+00:00")) > datetime.fromisoformat(original["created_at"].replace("Z", "+00:00"))
        assert restored[0]["read_at"] == restored[0]["created_at"]
        assert owner.call("GET", notifications + "/unread-count", 200)["count"] == before - 1
    owner.call("PATCH", notifications + "/read-all", 204)
    assert owner.call("GET", notifications + "/unread-count", 200)["count"] == 0
    owner.call("DELETE", first_location, 404)
    visitor.call("DELETE", first_location, 204)
    assert len(anonymous.call("GET", comments, 200)["items"]) == 1

    chat = owner.call("POST", PFX + "/chats", 201, {"user_id": visitor_id})
    chat_path = PFX + f"/chats/{chat['chat_id']}/messages"
    message = owner.call("POST", chat_path, 201, {"body": "Test message"})
    assert visitor.call("GET", chat_path, 200)
    assert owner.call("GET", PFX + "/chats", 200)
    owner.call("DELETE", chat_path + f"/{message['message_id']}", 204)
    deleted = visitor.call("GET", chat_path, 200)
    assert deleted[0]["deleted_at"] and deleted[0]["body"] == ""


    visitor.call("DELETE", pin_endpoint + "/like", 200)
    visitor.call("DELETE", PFX + f"/users/{owner_id}/subscription", 204)
    assert visitor.call("GET", subscriptions, 200)["users"] == []
    owner.call("DELETE", board + f"/pins/{pin_id}", 204)
    owner.call("DELETE", board, 204)
    owner.call("DELETE", pin_endpoint, 204)
    anonymous.call("GET", comments, 404)
    owner.call("PATCH", PFX + f"/social/comments/{second['id']}", 404, {"body": "deleted pin"})
    owner.call("POST", PFX + "/auth/logout", 204)
    owner.call("GET", PFX + "/users/me", 401)
    print("Public HTTP integration passed")


if __name__ == "__main__":
    verify()
