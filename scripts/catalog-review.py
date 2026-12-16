"""Show catalog changes that affect what a shortcut launches."""

import json
import sys
from pathlib import Path


LAUNCH_FIELDS = (
    "kind", "owner", "repo", "ref", "path", "command", "runner", "cwd", "url",
)


def mappings(path):
    tools = json.loads(Path(path).read_text(encoding="utf-8"))["tools"]
    return {
        tool["id"]: {
            "aliases": sorted(tool.get("aliases", [])),
            **{
                channel: {
                    field: target[field] for field in LAUNCH_FIELDS if target.get(field)
                }
                for channel in ("default", "beta")
                if (target := tool.get(channel)) is not None
            },
        }
        for tool in tools
    }


def main():
    before, after = (mappings(path) for path in sys.argv[1:])
    lines = []
    for shortcut in sorted(before.keys() | after.keys()):
        previous, current = before.get(shortcut), after.get(shortcut)
        if previous == current:
            continue
        action = "Added" if previous is None else "Removed" if current is None else "Changed"
        lines.append(f"{action} {json.dumps(shortcut)}")
        for field in ("aliases", "default", "beta"):
            old_value = (previous or {}).get(field)
            new_value = (current or {}).get(field)
            if old_value == new_value:
                continue
            if old_value:
                lines.append(f"  - {field} {json.dumps(old_value)}")
            if new_value:
                lines.append(f"  + {field} {json.dumps(new_value)}")
    if lines:
        print("## Catalog launch changes\n\n```text\n" + "\n".join(lines) + "\n```")


if __name__ == "__main__":
    main()
