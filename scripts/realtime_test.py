"""Integration tests against a disposable migrated stack. Requires websockets >=15."""
from datetime import datetime, timezone
from pathlib import Path
import json
import uuid

from websockets.sync.client import connect
from websockets.exceptions import InvalidStatus
from functional import Browser, PFX, ORIGIN, upload, user, wait


def watch(client, path):
    cookie = "; ".join(f"{c.name}={c.value}" for c in client.jar)
    return connect(ORIGIN.replace("http", "ws", 1) + PFX + path, origin=ORIGIN,
                   additional_headers={"Cookie": cookie}, open_timeout=5, proxy=None)


def event(ws, kind):
    item = json.loads(ws.recv(timeout=4))
    assert item["type"] == kind, item
    return item


def quiet(ws):
    try:
        raise AssertionError(ws.recv(timeout=0.25))
    except TimeoutError:
        pass


def verify():
    wait()
    author, follower, other = Browser(), Browser(), Browser()
    aid, _ = user(author, "artist")
    fid, _ = user(follower, "fan")
    oid, _ = user(other, "other")
    profile = PFX + "/users/me"
    now = datetime.now(timezone.utc).year
    for year, code in [(now+1, 400), (now-126, 400), (now-125, 200), (now, 200)]:
        date = f"{year}-01-01"
        v = author.call("PATCH", profile, code, {"birth_date": date})
        if code == 200:
            assert v["birth_date"].startswith(date)
        elif year < now:
            assert v["fields"]["birth_date"] == "maximum_age_125"
        tag = "birth" + uuid.uuid4().hex[:8]
        Browser().call("POST", PFX + "/auth/register", 201 if code == 200 else code,
                       {"user_tag": tag, "name": tag, "password": "Registration2026", "birth_date": date})
    for invalid in [None, "2023-02-29", ""]:
        author.call("PATCH", profile, 400, {"birth_date": invalid})
    photo = Path("templates/pin1.jpg")
    data, content = upload({"birth_date": "2000-02-29T00:00:00.000Z"}, photo)
    v = author.call("PATCH", profile, 200, (data.replace(b'name="image"', b'name="avatar"'), content))
    assert v["avatar_url"] and v["birth_date"].startswith("2000-02-29")
    for path in ["/chats/ws", "/notifications/ws"]:
        try:
            with watch(Browser(), path):
                raise AssertionError("Anonymous connection allowed")
        except InvalidStatus as e:
            assert e.response.status_code == 401, e
    with watch(follower, "/notifications/ws") as notifications, watch(other, "/notifications/ws") as outsider:
        follower.call("POST", PFX+f"/users/{aid}/subscription", 204)
        pin = author.call("POST", PFX+"/pins", 201, upload({"name": "New pin"}, photo))
        pid = pin["pin_id"]
        notice = event(notifications, "notification")["notification"]
        assert notice["type"] == "new_pin" and notice["resource_id"] == pid and notice["actor_id"] == aid
        assert notice["actor_avatar_url"].startswith("/images/")
        assert notice == follower.call("GET", PFX+"/notifications", 200)["items"][0]
        quiet(outsider)
        board = author.call("POST", PFX+"/desks", 201, {"name":"My board", "entry_status":0})
        author.call("POST", PFX+f"/desks/{board['desk_id']}/pins/{pid}", 204)
        card = follower.call("GET", PFX+f"/users/{aid}/desks", 200)["desks"][0]
        assert card["pins_count"] == 1 and card["preview_images"] == [pin["image_url"]]
        cover, mime = upload({}, photo)
        board_path = PFX + f"/desks/{board['desk_id']}"
        changed = author.call("PATCH", board_path, 200, (cover.replace(b'name="image"', b'name="avatar"'), mime))
        avatar = changed["avatar_img_url"]
        card = author.call("GET", PFX + "/desks/me", 200)["desks"][0]
        assert card["avatar_img_url"] == avatar and card["preview_images"] == [avatar, pin["image_url"]]
        author.call("PATCH", board_path, 200, {"remove_avatar": True})
        card = author.call("GET", PFX + "/desks/me", 200)["desks"][0]
        assert card["preview_images"] == [pin["image_url"]]
        comments = PFX+f"/social/pins/{pid}/comments"
        parent = follower.call("POST", comments, 201, {"body":"Question"})
        reply = author.call("POST", comments, 201, {"body":"Answer","parent_id":parent["id"]})
        assert reply["parent_id"] == parent["id"] and reply["author_avatar_url"].startswith("/images/")
        assert author.call("GET", comments+"?limit=1", 200)["total_count"] == 2
        assert author.call("GET", comments+"?before_id=1", 200)["total_count"] == 2
        own = follower.call("POST", comments, 201, {"body": "Remove me"})
        follower.call("DELETE", PFX+f"/social/comments/{own['id']}", 204)
        assert follower.call("GET", comments, 200)["total_count"] == 2
        second = other.call("POST", PFX+"/pins", 201, upload({"name":"Another"},photo))
        author.call("POST", PFX+f"/social/pins/{second['pin_id']}/comments",404,{"body":"Cross","parent_id":parent["id"]})
        target = PFX+f"/social/comments/{parent['id']}"
        other.call("DELETE",target,404)
        author.call("DELETE",target,204)
        author.call("POST",comments,404,{"body":"Deleted","parent_id":parent["id"]})
        assert author.call("GET",comments,200)["total_count"] == 1
        author.call("DELETE", PFX+f"/pins/{pid}",204)
        assert not follower.call("GET",PFX+"/notifications",200)["items"]
    chats = PFX+"/chats"
    with watch(follower,"/chats/ws") as inbox, watch(other,"/chats/ws") as outsider:
        chat = author.call("POST", chats, 201, {"user_id":fid})["chat_id"]
        messages = chats+f"/{chat}/messages"
        read = chats+f"/{chat}/read"
        def state():
            row = next(c for c in follower.call("GET",chats,200) if c["chat_id"] == chat)
            return row["unread_count"],row["last_read_message_id"]
        assert state() == (0,0)
        ids = []
        for body in ["One","Two"]:
            msg = author.call("POST",messages,201,{"body":body})
            ids.append(msg["message_id"])
            assert event(inbox,"message")["message"] == msg
        quiet(outsider)
        assert state() == (2,0)
        assert author.call("GET",chats,200)[0]["unread_count"] == 0
        other.call("PATCH",read,404)
        follower.call("PATCH",read,403,csrf=False)
        follower.call("PATCH",read,404,{"last_read_message_id":999999})
        follower.call("PATCH",read,204,{"last_read_message_id":ids[0]})
        assert state() == (1,ids[0])
        follower.call("PATCH",read,204)
        follower.call("PATCH",read,204,{"last_read_message_id":ids[0]})
        assert state() == (0,ids[1])
        mid=author.call("POST",messages,201,{"body":"Temporary"})["message_id"]
        event(inbox,"message")
        author.call("DELETE",messages+f"/{mid}",204)
        assert event(inbox,"message_deleted")["message_id"] == mid
        assert state() == (0,ids[1])
        with watch(author, f"/chats/{chat}/ws") as dialog:
            dialog.send(json.dumps({"type": "message", "body": "From socket"}))
            assert event(inbox, "message")["message"]["body"] == "From socket"
            assert event(dialog, "message")["message"]["body"] == "From socket"
        chat2=other.call("POST",chats,201,{"user_id":fid})["chat_id"]
        other.call("POST",chats+f"/{chat2}/messages",201,{"body":"Second chat"})
        assert event(inbox,"message")["message"]["chat_id"] == chat2
    print("Realtime, permissions, read cursors, replies, avatars, desk cards and ages passed")


if __name__ == "__main__":
    verify()
