# Release Notes

Changes accumulated since the last release. Published as a versioned section at
the next release. Until then, items live under **Unreleased**.

A **breaking change** is one that requires action from an existing user before
they can keep using AI-Cabin as before (migration step, removed command, changed
format). Add it here as soon as it lands so the upgrade guide is ready at
release time.

## Unreleased

- **Desk skeletons slimmed down.**
  The shipped desk skeletons were rewritten on a single rule: the full document is the common human/LLM reference, and skills only point to it.
  The embedded `minimal` desk (the `cabin setup` default) deduplicates its AGENTS.md and reduces the retro-process skill to a pointer to `retro.md`.
  The `rich-fr` and `rich-en` skeletons lose their DEVELOPMENT.md (absorbed by AGENTS.md) and six standalone skills (design protocol, Makefile awareness, proactive reading, semantic commit, task closing, workflow protocol) whose rules now live in AGENTS.md.
  The remaining skills reference the docs instead of duplicating them, and the `~/desk` invariant is applied throughout.
  The rewrite follows the writing-for-agents principles (single source of truth, progressive disclosure).

## v1.8.0

### Changes

- **Go toolchain bumped to 1.27 across cabins and templates.** The Go cabins (pi-go, opencode-go) and `cabin authoring init` now default to the `golang:1.27-trixie` base image (`--image` still overrides), the embedded `go` feature installs Go 1.27.4 when opted in with `go: {install: true}` (the `version` attr still overrides), and the go_makefile/go_taskfile project skeletons generate a `go 1.27` `go.mod`. The AI-Cabin module itself now builds with Go 1.27.4.

- **pi agent updated to v1.8.0.** The pi-go cabin and the embedded agent-pi fragment build pi v1.8.0 (was v1.1.0); the release line fixes the 300-second request-timeout wall seen on v1.1.0 (undici 8.12.4, stream timeouts only apply while waiting for response headers), retries connection resets instead of failing the turn, and stops keeping every loaded skill's full SKILL.md in memory. Override at build time with `PI_VERSION=<tag> docker compose build`; the compose build arg falls back to v1.8.0.

- **pi self-update is disabled inside the cabin.** `pi update` in the container now runs `false` (`selfUpdateCommand` in the agent's `settings.json`, mirrored by `PI_SELF_UPDATE_COMMAND=false` baked into the image env) so it cannot replace the cabin-managed binary. To update pi, bump `PI_VERSION` and rebuild the cabin.

- **pi telemetry config dropped.** pi 1.7.0 removed telemetry reporting upstream; the cabin no longer sets `enableInstallTelemetry` in the agent `settings.json` nor `PI_TELEMETRY` in the compose env. A stale `enableInstallTelemetry` key in an already-rendered `settings.json` is ignored by pi and safe to delete.

- **Fragments authoring (`cabin authoring fragments`).** `<cabin>/fragments/`
  is the cabin's local override layer for the embedded fragments: it shadows
  them file-by-file (first-wins, same relative path), for the active bundles
  (`header agents:/features:`).
  - `materialize <cabin>` copies every fragment of the active bundles into
    `<cabin>/fragments/` for in-place editing. Existing files are skipped so
    edits survive re-runs; `--force` overwrites them.
  - `list <cabin>` lists every bundle of the fragment fallback chain (layers
    and embedded) with the help text of its `blueprint.yaml` and its enabled
    state for the cabin (header `agents:/features:`); bundles without help
    text are listed with a marker.
  - `diff <cabin>` shows what differs from the embedded layer: a unified diff
    of each differing file, the local-only files (survive pruning), and the
    embedded files that stay in effect. Exit 0 when the layers are in sync,
    1 otherwise (git-style). `--all` also lists the byte-identical files.
  - `prune <cabin>` removes the files that have become byte-identical to the
    embedded layer, plus the dirs that become empty (down to
    `<cabin>/fragments/` itself). Only the genuine overrides survive.
    `--dry-run` lists what would be removed.

## v1.7.0

### Changes

- **pi agent disables telemetry without disabling network checks.** `pi-go` now sets `PI_TELEMETRY=0` (replacing `PI_OFFLINE=0`) so telemetry is off while network checks remain active; version checks stay disabled via `PI_SKIP_VERSION_CHECK=1`.

- **Runtime includes for `.tmpl` fragments (`include`, `includeDir`, `includePattern`).** A fragment assembles multi-file content at render time from a self-describing shell: `include` renders one sibling file, `includeDir` ranges over every `.tmpl` in a directory, and `includePattern` matches files against a regex over basenames (a named `key` group, group 1, or the stem becomes the output key). Includes resolve at runtime against the merged fragment FS, so a layer can override a single provider file without touching the shell.

- **agent-pi `models.json` is a shell over per-provider files.** The `models.json` fragment now ranges over `provider-*.json.tmpl` files (one file per provider) and assembles them into `{"providers": {…}}` at render time. Add or replace a provider by dropping a `provider-<name>.json.tmpl` file — no shell edits. Rendered provider content is trimmed of surrounding whitespace, so multi-provider JSON is formatted cleanly (separator comma on the correct line, no stray blank lines).
- **Scaleway provider: updated model list.** Added models and updated specs and costs for the Scaleway provider.

## v1.6.0

### Breaking changes

- **Cabin builds require the `cabin setup` host-deps stage.** The `deps` task
  no longer reads the host layout (`~/.local/bin/greywall`,
  `~/.local/share/greyproxy/ca-cert.pem`): it copies the greywall binary and
  the greyproxy CA certificate from a stage `cabin setup` maintains under
  `$XDG_STATE_HOME/ai-cabin/host-deps/`, so the same cabin builds on Linux
  and macOS. A missing stage fails the build on a `deps` precondition
  pointing at `cabin setup` instead of failing later inside `docker build`.
  - **Migration**: run `cabin setup` once before your next `cabin build`; the
    host paths now only feed the stage.

### Changes

- **`cabin shell` / `cabin greyshell` forward args to the container shell.**
  `cabin greyshell -c 'echo toto'` runs a one-off command in the greywall
  sandbox (same for `cabin shell` in the plain container). `-c/--command` is
  a shorthand for `-- -c <cmd>`; any other shell flag passes through after
  `--` (`cabin greyshell -- -xc '<cmd>'`).

- **Host deps staging is cross-platform and per-arch.** The stage holds one
  greywall per architecture slot (`amd64/`, `arm64/`) plus the certificate.
  `cabin setup` stages each slot from the host binary when it is a linux ELF
  (`$PATH`, `~/.local/bin/greywall`), else from the pinned greywall release
  download (v0.3.7).
  - The CA certificate stages from the greyproxy state path of the host
    platform (XDG data on Linux, `Application Support` on macOS) or
    `AI_CABIN_GREYPROXY_CA`, and is never downloaded.
  - `AI_CABIN_GREYWALL_ARCHES` picks the slots to stage — the host arch by
    default, plus amd64 on an arm64 macOS host (Rosetta runs amd64 cabins);
    a dual-arch Linux host stages both with
    `cabin setup --var AI_CABIN_GREYWALL_ARCHES=amd64,arm64`. The image
    build installs the greywall slot matching the image arch (detected
    inside the image, never from the host), so a cross-arch cabin needs
    only the compose `platform:`.
  - The stage is hand-editable: a patched greywall dropped in a slot is used
    by every build until the next `cabin setup` re-stages the slots it
    resolves.

### Fixes

- `.bash_history` writable from `greyshell`.

## v1.5.0

### Breaking changes

- **The opencode web UI is now opt-in.** A cabin running the opencode agent
  starts the agent exec-only by default: no web server, no `9090` port, no
  `OPENCODE_SERVER_PASSWORD` (the container command falls back to
  `sleep infinity`; the TUI stays available via `task opencode`). The web
  server is declared explicitly with the new agent attr — the header entry
  `- opencode` becomes `- opencode: {web: cmd}` (the same inline form works
  in the authoring flags: `--agents 'opencode: {web: cmd}'`). The attr
  accepts `cmd` or `true` (case-insensitive) to turn the server on; any
  other value keeps the cabin exec-only.
  - **Migration**: the web pieces (Dockerfile CMD, compose ports and
    password env, Taskfile GREYWALL_ARGS) live in the generated files, so
    switching means editing the `Taskfile.yml` header and regenerating with
    `cabin authoring new --force` (`cabin build` alone never rewrites them).
    To keep the web UI on an existing cabin: `- opencode` becomes
    `- opencode: {web: cmd}`. To drop it: regenerate with the bare entry.
    Cabins generated after the upgrade follow the header from the start.

### Changes

- **pi agent bumped to v1.1.0** — cabins running the pi agent (the `pi-go`
  reference cabin, and new cabins built from the `agent-pi` fragment) now
  install pi v1.1.0 instead of v0.72.1. Pi runs fullscreen by default: the
  session renders on an alternate screen with an internal transcript
  (PageUp/PageDown scrolling, transcript dumped into the terminal buffer on
  exit), and colors follow the terminal palette. Users who prefer the classic
  terminal scrollback run pi with `--tui-mode regular` or set `tuiMode` to
  `"regular"` in pi settings. The pi download now uses the canonical
  `earendil-works/pi` repository (the project moved from `badlogic/pi-mono`;
  old URLs keep redirecting). From v0.77.0 on, API key/header credentials in
  configs are `$VAR`/`${VAR}` references instead of bare env names; the
  `agent-pi` models template renders the right syntax for the installed pi
  version (shipped via the cabin Taskfile `PI_VERSION`).

- **Canonical key order for profile variables** — profile files written by the
  CLI (`cabin profile init`, `set`, `append/prepend`, `use`) now list
  `AI_CABIN_HOME` and `AI_CABIN_DESK` first, then the other `AI_CABIN_*`
  variables alphabetically, then the rest alphabetically, instead of plain
  alphabetical order: the variables a profile edit starts from lead the
  `vars:` block for human editors. The same order applies everywhere the CLI
  shows a variable map (`cabin profile show`, the `cabin setup`/`profile init`
  output, the `profile set` confirmation, the environment-shadowing warning,
  `cabin setenv`), so files and console listings agree. Existing profiles keep
  working unchanged: the order applies when the CLI next saves the file,
  hand-edited files are left untouched.

- **opencode agent bumped to v1.18.35** — cabins running the opencode agent
  (the `opencode-go` reference cabin, and new cabins built from the
  `agent-opencode` fragment) now install opencode v1.18.35 instead of v1.4.9,
  catching up with the upstream project (now hosted at `anomalyco/opencode`;
  the download URL already pointed there). The generated `opencode.json` sets
  `"autoupdate": false`: the container stays deterministic, the binary is
  exactly the version pinned by the image build. Sessions and config carry
  over as-is (the storage was already SQLite on 1.4.9, the `opencode.json`
  format is unchanged), and the Scaleway model catalog is auto-discovered
  from the provider API — the Deepseek/GLM/Qwen models appear in the model
  picker without explicit declarations in the fragment.

## v1.4.0

### Changes

- **`cabin profile append|prepend <var> <value>`** — add a value at the end or
  beginning of a comma-separated profile list variable (`CREDENTIAL_INJECT`,
  `AI_CABIN_LAYER_DIRS`, `AI_CABIN_FRAGMENTS_DIRS`, ...) without retyping the
  whole list: `cabin profile append CREDENTIAL_INJECT MY_CRED` is a one-liner.
  Only the target variable is persisted (the global `--var` entries stay a
  temporary override, unlike `cabin profile set` which persists them), and an
  already-present value is skipped, so re-running the same append/prepend is a
  no-op for scripts and idempotent setup lines.

- **`cabin profile get <var>`** — print the raw value of a profile variable on
  stdout, without labels, so a command substitution can use it directly:
  `$(cabin --profile work get SCW_PROJECT_ID)`. The value read is the persisted
  one from the profile selected by `--profile` (default: the current one). A
  missing variable exits non-zero with a message on stderr; a variable set to
  an empty value prints an empty line and exits 0. When a same-named
  environment variable shadows the printed value (the runtime view would
  override it), a warning goes to stderr without polluting the value.

- **New `cabin compose <args...>` passthrough** — run an arbitrary `docker compose` command on the current cabin's stack without eval-ing `cabin setenv` and cd-ing into the cabin dir: `cabin compose restart apache` after editing a sidecar service's conf files, `cabin compose logs -f apache`, .... The command resolves the same env as the other lifecycle commands (compose project name, greywall profile, profile vars) so it targets the current `(profile, cabin)` instance, and forwards args verbatim to `docker compose`. No `prepare` step runs (raw passthrough; `cabin up|down|build|restart` remain the managed lifecycle). Also available standalone as the new shared lifecycle target `task docker-compose -- <args>`.

- **`port-forward` decoupled local and target ports** — the bundle accepts an
  optional `listen` attr (`port-forward: {port: 80, host: apache, listen: 8080}`):
  socat listens on `listen` (default: the target `port`) and still forwards to
  `host:port`. A target port already bound inside the container no longer
  blocks the bridge, and the local port can be picked to match the one
  published to the host.

- **`install.d` download steps are now architecture-aware** — the fragment
  deps install scripts (pi, opencode, and the opt-in Go toolchain) resolve
  the target architecture once via `uname -m` and pick the matching release
  asset instead of hardcoding x86_64/amd64 URLs, so the same fragments build
  amd64 and arm64 images. ripgrep is bumped from 14.1.1 to 15.2.0 (the only
  pin without an arm64 asset).

- **`BackupCreator` backups are now timestamped** — `<file>.cabin-bak.<YYYYMMDD-HHMMSS>` (UTC, lexicographically sortable), disambiguated with a `-2`/`-3`... suffix when two backups land in the same second, instead of the former single-slot `.cabin-bak` that was overwritten at each setup re-run. A diff no longer erases the previous backup: each change keeps its own generation. The `.cabin-bak` prefix is kept stable, so backups stay findable by pattern (`find`, `gitignore`). The mark for cleanup is left to the user (`find`/`git status`) — cleanup is not automated.

- **Agents can no longer edit their own AGENTS.md** — the instruction files
  the cabins generate (`~/.pi/agent/AGENTS.md` for pi,
  `~/.config/opencode/AGENTS.md` for opencode) are read-only inside the
  greywall sandbox: the agent keeps reading them, edits belong to the user.
  The masters stay the desk `AGENTS.md` and the shipped workspace fragment,
  which `cabin up` concatenates into the generated file at every start.

### Fixes

- **`profile set` nothing-to-persist hint** — the error printed when
  `cabin profile set` is invoked with nothing to persist now suggests only the
  canonical `KEY=VALUE` form, dropping the `--var KEY=VALUE` mention.

- **Authored Dockerfiles force root for install steps** — the Dockerfile
  generated by `cabin authoring new` now starts with `USER root` right after
  `FROM` (a no-op on root-ending bases), so the apt/`install.d`/`useradd`
  steps no longer fail with permission denied on base images that end on a
  non-root user. The redundant first `WORKDIR` before the chown is dropped —
  the final `WORKDIR` after the `USER` switch already carries the state. The
  writing guide documents the forced `USER root` and warns that the generated
  `useradd` fails when the base image already ships that user.

## v1.3.0

### Features

- **`cabin version`** — prints the cabin version derived from the Go build
  info: the VCS tag when the revision is exactly a release tag, else the
  module version from a `go install @VERSION` build, else `(devel)`. When
  built from a checkout it also prints the revision, build date and
  dirty-tree status, so the exact source revision is always pinned.

- **Selected profile override markers** — `cabin profile list` and
  `cabin profile show` now display the profile *actually* in effect. When
  the active profile is overridden by `--profile` or `AI_CABIN_PROFILE`, it
  is flagged `(current, from <source>)` and the overridden use-selected
  profile is shown `(overridden)`, so the reader sees which one wins.

- **Authoring parametrization** — `cabin authoring show`/`new` accept
  `--image <base>`, `--user <name>` and `--home <path>` to set the base image
  `FROM`, the container user and its home at assembly time. The resolved
  values (defaults included) are recorded in the
  `ai-cabin: {authored_with: {image, user, home}}` header with precedence
  flag > header > default, and rendered into the blueprint via
  `{<.Image>}/{<.User>}/{<.Home>}` delims (distinct from the `${...}`/`{{...}}`
  runtime vars).

- **`cabin authoring show --write-prefix <p>`** — materializes the three
  assembled files (instead of stdout) with the prefix prepended to each
  canonical name (`folder/` writes into that folder, `.new.` yields
  no-collision files beside the originals). It creates the folder and
  truncates existing files, independent of `--force`.

- **`profile set` accepts `KEY=VALUE` and `--var` batching** — `cabin profile
  set` now takes `KEY=VALUE` entries (single or many, for copy-pasting
  `VAR=value` lines) in addition to the `KEY VALUE` pair, merged with the global
  `--var` flags on the same command line (they win on key conflict); all are
  persisted in one atomic write, and an empty command line errors instead of
  silently doing nothing.

- **`--var` tab completion** — the global `--var` flag now completes with known
  profile variable names: the active profile's persisted vars (the
  `--profile`-selected profile if given) plus the known default keys
  (`AI_CABIN_HOME/DESK/WORKDIR`, `CONTAINER_WORKDIR`, `AI_CABIN_LAYER_DIRS`,
  `CREDENTIAL_*`, ...), formatted as `KEY=` so the cursor lands right after the
  `=`. Vars already given on the same command line are excluded.

- **`HOST_UID` build arg** — the generated Dockerfile aligns the container
  user's uid with the host at build time (`ARG HOST_UID=1000` + `useradd -u
  ${HOST_UID}`), passed by compose `build.args: HOST_UID=${HOST_UID:-1000}` and
  resolved by the lifecycle Taskfile (`HOST_UID` env > `id -u` > `1000`). The
  bind-mounted host dirs stay writable whatever the host uid, from committed
  files that never change.

### Fixes

- **Greywall profile denies `.env` in any directory** — the default workspace
  profile now denies reads of `.env`, `.env.*` via the `**/.env`, `**/.env.*`
  glob, so the exclusion holds in any subdirectory, not just at the workspace
  root.

## v1.2.0

### Features

- **Layer activation** — `AI_CABIN_LAYER_DIRS` activates a self-contained
  override root (per profile): `<layer>/fragments` prepends the fragment
  chain (below `AI_CABIN_FRAGMENTS_DIRS`), `<layer>/skeletons` joins the
  skeleton catalogue, and an optional `<layer>/layer.yaml` `vars:` block
  contributes **profile defaults**. Setting it at profile creation — via
  `--var AI_CABIN_LAYER_DIRS=...` or an exported env var at `cabin setup`/
  `cabin profile init` — persists it in the profile var. A layer may
  carry only some subdirs (a fragments-only root is valid and tolerated).

## v1.1.0

### Breaking changes

- **Containers must be torn down before upgrading.** Instances are now isolated
  per `(profile, cabin)` via a derived `COMPOSE_PROJECT_NAME` (`<profile>_<cabin>`,
  or `<cabin>` alone when no profile is selected). A cabin started before this
  change was created under the compose-default project (the directory basename),
  so the next `cabin up` starts it under a new project and the previous container
  is orphaned (not stopped, not found by `docker compose`).
  - **Migration**: run `cabin down <cabin>` (or `docker compose down` from the
    cabin dir) for every running cabin **before** updating. After the update,
    `cabin up` recreates each instance under its now-stable project name.

- **Cabin commands no longer take a positional `<cabin>`.** The target is
  resolved by the `--cabin` flag or the **current cabin** of the active
  profile (`cabin use <cabin>` sets it; it is sugar for
  `cabin profile set AI_CABIN_CURRENT_CABIN <cabin>`, resolution
  `--cabin` > env > profile var). The cabin registry moves to the root:
  `cabin add` / `cabin list` / `cabin scan` (the `cabin cabin` namespace is
  removed).
  - **Migration**: `cabin build <name>` / `cabin up <name>` / ... become
    `cabin --cabin <name> build` / `cabin --cabin <name> up` / ..., or set the
    current cabin once with `cabin use <name>` then run `cabin build` /
    `cabin up` / ...; `cabin task <name> <target>` becomes
    `cabin --cabin <name> task <target>` (or `cabin task <target>` after
    `cabin use <name>`); `cabin cabin add/list/scan` become
    `cabin add/list/scan`.

### Features

- **Per-profile instance isolation.** `cabin --profile A up <cabin>` and
  `cabin --profile B up <cabin>` now operate distinct instances (containers and
  networks) of the same cabin while sharing the image build. The compose project
  name is derived from the active profile and the cabin canonical name; the CLI
  injects it, and the standalone `task` path resolves it the same way via a
  `cabin internal compose-project-name` fallback.
- **`cabin ps` shows the active profile.** Each agent container is now listed
  with its profile, derived from the compose project label.
- **Authoring emits `image:` instead of `container_name:`.** The generated
  agent service pins the image name (shared across instances) and no longer
  sets a daemon-global `container_name` (which would collide across instances).

### Fixes

- **`GetActiveProfile` now honors `AI_CABIN_PROFILE`.** It previously resolved
  only `--profile` then the current profile from `config.yaml`, skipping the
  `AI_CABIN_PROFILE` env var that `cabin setenv` exports — so `cabin profile
  show`/`set` and the compose-project-name resolution diverged from
  `ResolveVars` on the standalone `task` path. The precedence is now uniform:
  `--profile` > `AI_CABIN_PROFILE` env > current profile.

## v1.0.0

Initial public release, see README.md
