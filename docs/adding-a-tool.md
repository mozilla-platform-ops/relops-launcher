# Add a tool to the catalog

[← README](../README.md)

Add the entry to [`quick_site/tools.json`](../quick_site/tools.json) and open a
pull request in `relops-launcher` for RelOps review. The launcher and the Quick
website use this same file.

## Choose a target

- **Source** for a shell or Python script, or a uv project with a console
  entry point. Use the GitHub `owner` and `repo`, and a repository-relative
  `path` to the script or project directory. Omit `path` for a project at the
  repository root. Project directories need committed `pyproject.toml` and
  `uv.lock` files. Set `command` if you need to select a specific entry point.
  See [Python environments](python-environments.md) for uv and Pipenv support.
- **Web** for a hosted tool. Set `kind` to `web` and provide its HTTPS `url`.
  The launcher opens it in the user's browser.
- **Release binary** for Fleetbench. Support for another release binary
  requires a launcher change. See [Release binaries](release-binaries.md).

Put the target under `default` for `relops run ID`, or under `beta` for
`relops run -b ID`. You can supply both with independent settings. A source
target follows the repository's default branch if you omit `ref`. To select a
specific revision, use a pushed branch, tag, or full commit SHA. Make sure your
coworkers can fetch the source repository over GitHub SSH.

## Add the entry

Choose a unique `id` and any aliases from the same namespace. Use lowercase
letters, digits, dots, underscores, or hyphens, starting with a letter or digit.
Add a display `name`, a short `description`, and `when_to_use`
guidance that gives a concrete reason to choose the tool. Update the catalog's
top-level `revision` using its existing date-and-counter format.

For each target, describe the interpreter or initial dependency setup, network
and account access, and credentials or scopes for the operations that need them.
Use `prerequisites` for the summary and `documentation` for a link to upstream
setup instructions. Use `data_files` for user-facing file paths and
`setup_guides` for applicable [shared setup guides](../quick_site/README.md#shared-setup-guides).
If you include `example_args`, choose a safe first invocation such as
`--help`, when supported. Those arguments appear in the website's example
command. An [optional tool guide](../quick_site/README.md#tool-pages-and-guides)
can walk through a task with the tool.

For a source entry, start with this shape and substitute your tool's details.

```json
{
  "id": "pool-report",
  "name": "Pool Report",
  "description": "Summarize recent worker pool activity.",
  "when_to_use": "Use this when you need a quick report of which pools have recent failures.",
  "default": {
    "kind": "source",
    "owner": "mozilla-platform-ops",
    "repo": "pool-report",
    "path": "scripts/report.py",
    "prerequisites": "Python 3 and GitHub SSH access.",
    "documentation": "https://github.com/mozilla-platform-ops/pool-report#readme",
    "example_args": ["--help"]
  }
}
```

For a web entry, use this shape. The catalog's `hangar` entry is a live example.

```json
{
  "id": "pool-dashboard",
  "name": "Pool Dashboard",
  "description": "Browse worker pool status.",
  "when_to_use": "Use this to find which pools have recent failures before opening individual task logs.",
  "default": {
    "kind": "web",
    "url": "https://pool-dashboard.example.org/",
    "prerequisites": "A web browser and an account with dashboard access."
  }
}
```

## Verify and open a pull request

1. From this repository's root, run `just test build` using Go and just.
   Check the new entry with `./bin/relops info ID`.
2. For a source target, run `just check-tools` after the target ref is pushed.
   It uses your GitHub SSH access to check refs and paths across the catalog
   without running tools. Run the new target with a supported help or read-only
   command from a working directory outside the tool's checkout. For example,
   use `./bin/relops run ID --help` or `./bin/relops run -b ID --help`.
   Source checkouts are temporary, so verify where the tool saves any output
   users need to keep. For a web target, run `./bin/relops run ID` (add `-b`
   before the ID for beta) and confirm the browser can reach the intended page
   with the stated access.
3. If you added a tool guide or want to review the generated page, run
   `just site-check` (requires Node), then `just serve`. Open
   `http://localhost:8080/tools/ID/`, replacing `ID` with the canonical ID.
4. In the pull request, explain what the tool is for, which target and channel
   you chose, and what you verified. Include any checks that access or platform
   limitations prevented you from running. Request review from RelOps. If an
   existing shortcut changes, the Actions summary shows the previous and new
   targets. Give a replacement tool its own ID when it serves a different
   purpose.

## After your PR merges

You can test the entry locally and submit your PR without signing credentials.
Once catalog updates are enabled in the signed launcher, a change to
`quick_site/tools.json` on `master` queues the **Publish catalog** workflow.
After RelOps approves publishing, compatible launchers pick up the new entry
automatically on a daily background check. Coworkers can run `relops update`
to get it immediately. Andrew Erickson handles signing and macOS
notarization for full launcher releases, including the first release that enables
catalog updates. Quick gets the newer catalog when a full release is deployed
there. See the [release workflow](github-releases.md#catalog-only-releases).
