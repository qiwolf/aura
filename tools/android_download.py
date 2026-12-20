"""Refresh only the marked download blocks when both APK sources agree."""
import hashlib
import json
import os
from pathlib import Path
import re
import time
import urllib.request

CN = "https://aura.qlf.net.cn/android/"
GH = "https://github.com/qiwolf/aura/releases/download/"
API = "https://api.github.com/repos/qiwolf/aura/releases/tags/"
BLOCK = re.compile(r"<!-- android-download code=(\d+) -->.*?<!-- /android-download -->", re.S)
DOCS = [Path("README.md"), Path("docs/guide.md")]


def read(url, limit):
    headers = {"User-Agent": "Aura-download-links"}
    if url.startswith(API) and os.getenv("GH_TOKEN"):
        headers["Authorization"] = "Bearer " + os.environ["GH_TOKEN"]
    with urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=30) as res:
        data = res.read(limit + 1)
        if res.status != 200 or len(data) > limit or res.url != url:
            raise ValueError("Invalid response for " + url)
        return data


def release(item):
    tag = item["tag_name"]
    match = re.fullmatch(r"android-v(\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?)", tag)
    meta = re.findall(r"^<!-- aura-android versionCode=([1-9]\d{0,9}) minSdk=([1-9]\d{0,2}) -->\r?$",
                      item.get("body") or "", re.M)
    if not match or item.get("draft", True) or len(meta) != 1:
        raise ValueError("Not a published Android release")
    version = match[1]
    name = f"Aura-{version}.apk"
    asset, = [a for a in item["assets"] if a["name"] == name]
    if (asset["browser_download_url"] != GH + tag + "/" + name
            or not re.fullmatch(r"sha256:[a-f0-9]{64}", asset["digest"])
            or not 0 < asset["size"] <= 256 * 1024 * 1024):
        raise ValueError("Invalid APK metadata")
    return int(meta[0][0]), version, int(meta[0][1]), asset["size"], asset["digest"][7:]


def render(text, info, home):
    code, version, sdk, _, digest = info
    block, = BLOCK.finditer(text)
    if int(block[1]) > code:
        raise ValueError("Refusing to downgrade the download links")
    name = f"Aura-{version}.apk"
    system = "Android 9 及以上" if sdk == 28 else f"Android API {sdk} 及以上"
    links = (f"<!-- android-download code={code} -->\n"
             f"**[Android 最新版 · 国内下载 APK]({CN}{name})**　·　"
             f"[GitHub 备用下载]({GH}android-v{version}/{name})\n\n"
             f"`{version}` · {system} · ")
    if home:
        links += "[安装与升级](docs/guide.md#android-客户端)"
    else:
        links += f"SHA-256 `{digest}`"
    return BLOCK.sub(links + "\n<!-- /android-download -->", text)


def refresh(target=0):
    items = json.loads(read(CN + "releases.json", 2**20))
    info = max((release(r) for r in items if not r.get("draft", True)
                and r.get("tag_name", "").startswith("android-v")), key=lambda r: r[0])
    code, version, _, size, digest = info
    if code < target:
        return False
    tag = "android-v" + version
    texts = [p.read_text(encoding="utf-8") for p in DOCS]
    updated = [render(t, info, i == 0) for i, t in enumerate(texts)]
    print(f"Android {version} (versionCode {code})")
    if updated == texts and os.getenv("GITHUB_EVENT_NAME") == "schedule":
        return True
    github = json.loads(read(API + tag, 2**20))
    if release(github) != info:
        raise ValueError("GitHub and mirror disagree")
    apk = read(CN + f"Aura-{version}.apk", size)
    if len(apk) != size or hashlib.sha256(apk).hexdigest() != digest:
        raise ValueError("Mirror APK does not match GitHub")
    for path, before, after in zip(DOCS, texts, updated):
        if before != after:
            path.write_text(after, encoding="utf-8")
            print("Updated", path)
    print("Verified", digest)
    return True


if __name__ == "__main__":
    target = 0
    if os.getenv("GITHUB_EVENT_NAME") == "release":
        event = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())
        target = release(event["release"])[0]
    for delay in (0, 10, 20, 40, 60):
        time.sleep(delay)
        if refresh(target):
            break
    else:
        raise SystemExit("Mirror not ready. Scheduled workflow will retry.")
