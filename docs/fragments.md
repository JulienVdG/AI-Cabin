# Fragments: editing the upstream fragments

`<cabin>/fragments/` is the cabin's local override layer.
It shadows the embedded fragments file-by-file (first-wins, like `$PATH`): a file in `<cabin>/fragments/<bundle>/<path>` replaces the embedded one with the same relative path, for the **active** bundles (header `agents:/features:` — `agents: [pi]` activates `base` and `agent-pi`).

## Commands

### `cabin authoring fragments materialize <cabin>`

Copies every fragment of the active bundles from the embedded layer into `<cabin>/fragments/` for in-place editing:

```
$ cabin authoring fragments materialize ~/ai-cabin/myapp
Materialized 23 fragment(s) into /home/user/ai-cabin/myapp/fragments:
  agent-pi/deps/50-pi.sh
  base/deps/install.d/10-greywall.sh
  base/deps/install.sh
  ...
Skipped 5 existing file(s) (pass --force to overwrite)
```

Existing files are **skipped** (your edits survive re-runs); `--force` overwrites them.

### `cabin authoring fragments diff <cabin>`

Shows what the override layer differs from the embedded layer — unified diffs of the differing files, plus:

- **override-only files** (local content; prune keeps them);
- **embedded-only files** (in effect).

Exit `0` when the layers are in sync, `1` when they differ (git-style). `--all` also lists the byte-identical files.

```
$ cabin authoring fragments diff ~/ai-cabin/myapp
1 file(s) differ from the embedded layer:

=== agent-pi/setup/models.json.tmpl ===
--- agent-pi/setup/models.json.tmpl
+++ agent-pi/setup/models.json.tmpl
@@ -1 +1,2 @@
-"provider": "scaleway"
+"provider": "idol",
...
Summary: 1 differ, 0 override-only, 0 embedded-only, 22 identical
```

### `cabin authoring fragments prune <cabin>`

Removes every file that has become byte-identical to the embedded layer (and the dirs that become empty, down to `<cabin>/fragments/` itself when it is the last thing left).
Only the genuine overrides survive: the differing files and the local-only files.

```
$ cabin authoring fragments prune ~/ai-cabin/myapp
Pruned 20 file(s) identical to the embedded layer:
  base/deps/install.d/20-entrypoint.sh
  ...
Removed 2 empty dir(s):
  /home/user/ai-cabin/myapp/fragments/base/deps/install.d/
  /home/user/ai-cabin/myapp/fragments/base/
```

`--dry-run` lists what would be removed.

### `cabin authoring fragments list <cabin>`

Lists every bundle of the fragment fallback chain (layers and embedded) with the help text of its `blueprint.yaml`, marked when it is active for the cabin (header `agents:/features:`).

```
$ cabin authoring fragments list ~/ai-cabin/myapp
agent-pi (enabled)
  agent-pi installs the pi agent ...
base (enabled)
  Base is always active: it installs the greywall sandbox, ...
port-forward
  (no help available)
```

Bundles are listed alphabetically; the active ones carry the `(enabled)` marker.
A bundle without a `help:` entry is shown with the `(no help available)` marker.

## Workflow

```
cabin authoring fragments materialize <cabin>   # bring upstream into the layer
# ... edit the fragments ...
cabin authoring fragments diff <cabin>         # after an AI-Cabin update:
                                               # what changed upstream?
cabin authoring fragments list <cabin>         # what every bundle offers, and
                                               # which are active for this cabin
cabin authoring fragments prune <cabin>        # drop what is back in sync
```

Notes:

- Comparison is **raw bytes** (`.tmpl` files are compared as source).
- An empty or absent `<cabin>/fragments/` means the cabin runs on the embedded fragments; prune may remove the directory itself — that is the zero state.
- Planned: a top-level `cabin fragments` will cover the same three operations for **layers** (`<layer>/fragments/`, reference = resolved chain minus the layer) when the layer-editing epic lands.
