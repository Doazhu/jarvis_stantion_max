#!/usr/bin/env python3
import json, os, stat, sys

NEW_HOST = "127.0.0.1"


def die(msg):
    sys.exit("bridge-listen: " + msg)


def load(path):
    try:
        with open(path, "rb") as f:
            raw = f.read()
    except OSError as e:
        die("cannot read %s: %s" % (path, e.strerror))
    try:
        obj = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as e:
        die("%s is not valid JSON: %s" % (path, e))
    if not isinstance(obj, dict):
        die("%s: top level is not an object" % path)
    listen = obj.get("listen")
    if not isinstance(listen, str) or ":" not in listen:
        die("%s: no string field listen" % path)
    return raw, obj, listen


def without_listen(obj):
    return {k: v for k, v in obj.items() if k != "listen"}


def entry(path):
    import hashlib

    return hashlib.sha256(path.encode("utf-8")).hexdigest()[:16]


def ensure_backup_dir(bd):
    if os.path.islink(bd):
        die("backup dir is a symlink")
    if os.path.isdir(bd):
        if stat.S_IMODE(os.stat(bd).st_mode) != 0o700:
            die("backup dir mode is not 0700: %s" % bd)
        return
    if os.path.exists(bd):
        die("backup path is not a directory: %s" % bd)
    os.makedirs(bd, 0o700)


def save_backup(bd, path, raw, st):
    name = entry(path)
    with open(os.path.join(bd, name + ".orig"), "wb") as f:
        f.write(raw)
    meta = "path=%s\nmode=%o\nuid=%d\ngid=%d\n" % (path, stat.S_IMODE(st.st_mode), st.st_uid, st.st_gid)
    with open(os.path.join(bd, name + ".meta"), "w") as f:
        f.write(meta)


def write_atomic(path, data, mode):
    tmp = path + ".listen-tmp"
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, mode)
    try:
        os.write(fd, data)
    finally:
        os.close(fd)
    os.chmod(tmp, mode)
    os.replace(tmp, path)


def apply_listen(bd, paths):
    ensure_backup_dir(bd)
    for path in paths:
        if not os.path.isabs(path):
            die("path is not absolute: %s" % path)
        if os.path.islink(path):
            die("%s is a symlink" % path)
        if not os.path.isfile(path):
            die("%s is not a regular file" % path)
        raw, obj, listen = load(path)
        st = os.stat(path)
        host, _, port = listen.rpartition(":")
        if host == NEW_HOST:
            print("%s already %s" % (path, listen))
            continue
        new_listen = NEW_HOST + ":" + port
        new_obj = dict(obj)
        new_obj["listen"] = new_listen
        if without_listen(new_obj) != without_listen(obj):
            die("%s: internal check failed" % path)
        save_backup(bd, path, raw, st)
        text = json.dumps(new_obj, ensure_ascii=False, indent=2)
        if raw.endswith(b"\n"):
            text += "\n"
        write_atomic(path, text.encode("utf-8"), stat.S_IMODE(st.st_mode))
        try:
            os.chown(path, st.st_uid, st.st_gid)
        except PermissionError:
            pass
        _, check_obj, check_listen = load(path)
        if check_listen != new_listen or without_listen(check_obj) != without_listen(obj):
            die("%s: verification after write failed" % path)
        print("%s listen %s -> %s" % (path, listen, new_listen))


def restore(bd):
    if not os.path.isdir(bd):
        die("no backup dir: %s" % bd)
    names = sorted(n for n in os.listdir(bd) if n.endswith(".meta"))
    if not names:
        die("no backups in %s" % bd)
    for n in names:
        meta = {}
        with open(os.path.join(bd, n)) as f:
            for line in f:
                k, _, v = line.strip().partition("=")
                meta[k] = v
        path = meta["path"]
        mode = int(meta["mode"], 8)
        uid = int(meta["uid"])
        gid = int(meta["gid"])
        base = n[: -len(".meta")]
        with open(os.path.join(bd, base + ".orig"), "rb") as f:
            raw = f.read()
        write_atomic(path, raw, mode)
        try:
            os.chown(path, uid, gid)
        except PermissionError:
            pass
        print("%s restored %d bytes" % (path, len(raw)))


def main():
    args = sys.argv[1:]
    if len(args) < 2:
        die("usage: bridge-listen.py apply <backup_dir> <file>... | bridge-listen.py restore <backup_dir> | bridge-listen.py check <file>...")
    cmd = args[0]
    if cmd == "apply" and len(args) >= 3:
        apply_listen(args[1], args[2:])
    elif cmd == "restore" and len(args) == 2:
        restore(args[1])
    elif cmd == "check" and len(args) >= 2:
        bad = 0
        for path in args[1:]:
            _, _, listen = load(path)
            print("%s listen %s" % (path, listen))
            if not listen.startswith(NEW_HOST + ":"):
                bad += 1
        if bad:
            sys.exit(1)
    else:
        die("usage: bridge-listen.py apply <backup_dir> <file>... | bridge-listen.py restore <backup_dir> | bridge-listen.py check <file>...")


if __name__ == "__main__":
    main()
