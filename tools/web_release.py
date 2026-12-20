"""Render the Web release in both manuals, without touching Android links."""
import argparse
from pathlib import Path
import re

START = "<!-- web-release -->"
END = "<!-- /web-release -->"


def version(tag):
    if not re.fullmatch(r"v(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}", tag, re.ASCII):
        raise ValueError(f"Invalid Web release tag: {tag}")
    return tuple(map(int, tag[1:].split(".")))


def render(root, notes, tag, check=False):
    version(tag)
    title, _, body = notes.strip().partition("\n\n")
    if title != "# " + tag or not body.strip() or "<!--" in body:
        raise ValueError(f"Update docs/web-release.md with # {tag} and upgrade instructions")
    block = (f"{START}\n**[Web {tag}](https://github.com/qiwolf/aura/releases/tag/{tag})**"
             f" · 固定版本镜像 `ghcr.io/qiwolf/aura:{tag[1:]}`\n\n{body.strip()}\n{END}")
    updates = {}
    for path in (root / "README.md", root / "docs/guide.md"):
        text = path.read_text(encoding="utf-8")
        if text.count(START) != 1 or text.count(END) != 1 or text.index(END) < text.index(START):
            raise ValueError(f"Invalid Web release markers in {path}")
        before, rest = text.split(START)
        previous, after = rest.split(END)
        current = re.search(r"\[Web (v[\d.]+)\]", previous)
        if current and version(current[1]) > version(tag):
            raise ValueError(f"Refusing to downgrade {path}")
        new = before + block + after
        if new != text:
            updates[path] = new
    if updates and check:
        raise ValueError("Outdated release docs: " + ", ".join(map(str, updates)))
    for path, text in updates.items():
        path.write_text(text, encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    parser.add_argument("--root", type=Path, default=Path("."))
    parser.add_argument("--latest")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.latest and version(args.tag) < version(args.latest):
        parser.error("Older releases cannot replace latest")
    render(args.root, Path("docs/web-release.md").read_text(encoding="utf-8"), args.tag, args.check)
