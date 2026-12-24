# Contributing / Branch Policy

- `main` = production. Don't push directly; open a PR from `dev` (or a feature branch) into
  `main` and let CI go green first.
- `dev` = default branch, integration target for day-to-day work and feature branches.
- Feature branches: branch off `dev`, PR back into `dev`.
- Repo admins (`OpenSRO`, `opensro`) can push/force-push directly if genuinely needed
  (hotfix, fixing a bad merge) — everyone else goes through a PR.

## Pull requests

Open them against `dev`. These checks run, on GitHub's own machines:

| Check | What it wants |
|---|---|
| Pull request rules | no game data, built files, archives or files over 1 MB in any commit; no conflict markers |
| Build & test server (Go) | builds, `gofmt`, generated files up to date, `go vet`, all tests |
| Validate client (Godot) | imports, every script compiles, all client suites |
| Native readers (Rust) | the native library builds; the client suites pass with it loaded |
| Guard against committed pk2/game assets | no game files in the repository |

- **No checks at all?** The pull request conflicts with `dev`, or a maintainer still has to
  approve the run. Merge or rebase onto `dev` first.
- Leave `docs/WORLD_ISSUES.md`, `docs/release_notes/` and `FEATURES.md` alone: every release
  writes them, so they conflict. Describe the change in the pull request; the maintainer adds
  the entry, its round number and the version.
- Add a test that fails without the change.

## Your name on your work

Commit under your own name, with an email address linked to your GitHub
account (GitHub's `noreply` address works). GitHub credits a commit to the
account its author email belongs to, not to whoever opened the pull request.
Merged work is also listed in [CONTRIBUTORS.md](CONTRIBUTORS.md).
