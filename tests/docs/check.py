"""Check repository-relative inline links, headings and Make commands offline."""
import posixpath
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit


def headings(markdown):
    # The project uses ATX headings with simple, unique names.
    for title in re.findall(r"^#{1,6} +(.+)$", markdown, re.MULTILINE):
        yield re.sub(r"[^\w -]", "", title.strip().lower()).replace(" ", "-")


def main():
    paths = subprocess.check_output(["git", "ls-files", "-z"]).decode().split("\0")
    files = {Path(name) for name in paths if name and Path(name).is_file()}
    directories = {parent for path in files for parent in path.parents}
    docs = {path: path.read_text(encoding="utf-8") for path in files if path.suffix == ".md"}
    targets = set(re.findall(r"^([\w-]+):", Path("Makefile").read_text(), re.MULTILINE))
    errors = []
    linked = 0
    commands = set()
    for path, text in sorted(docs.items()):
        fenced = False
        for line_no, line in enumerate(text.splitlines(), 1):
            if line.startswith("```"):
                fenced = not fenced
                continue
            for name in re.findall(r"(?:^\s*|`|&&\s+)make ([\w-]+)", line):
                commands.add(name)
                if name not in targets:
                    errors.append(f"{path}:{line_no} unknown Make target {name}")
            if fenced:
                continue
            for link in re.findall(r"\]\(([^\s)]+)\)", line):
                url = urlsplit(link)
                if url.scheme or url.netloc:
                    continue
                linked += 1
                target = path
                if url.path:
                    target = Path(posixpath.normpath(posixpath.join(path.parent.as_posix(), unquote(url.path))))
                if target not in files and target not in directories:
                    errors.append(f"{path}:{line_no} missing tracked path {link}")
                elif url.fragment and target in docs and unquote(url.fragment) not in headings(docs[target]):
                    errors.append(f"{path}:{line_no} missing heading {link}")
        if fenced:
            errors.append(f"{path} has an unclosed code block")
    if errors:
        sys.exit("\n".join(errors))
    print(f"Checked {len(docs)} Markdown files, {linked} local links and {len(commands)} Make targets.")


if __name__ == "__main__":
    main()
