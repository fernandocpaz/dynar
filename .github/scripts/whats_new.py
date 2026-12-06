"""Require a user-facing summary for the precise release tag being built."""
import sys
from pathlib import Path


def section(markdown, version):
    found = False
    bullets = []
    for raw in markdown.splitlines():
        line = raw.strip()
        if line.startswith("#"):
            if found:
                break
            found = line == f"## {version}"
        elif found and line.startswith("- ") and line[2:].strip():
            bullets.append(line)
    if not bullets:
        raise ValueError(f"Add What's New bullets for {version} in internal/releasenotes/changes.md")
    if len(bullets) > 8 or any(len(line[2:]) > 240 for line in bullets):
        raise ValueError("What's New allows at most eight bullets, up to 240 characters each")
    return "\n".join(bullets)


if __name__ == "__main__":
    try:
        print(section(Path("internal/releasenotes/changes.md").read_text(encoding="utf-8"), sys.argv[1]))
    except ValueError as err:
        sys.exit(str(err))
