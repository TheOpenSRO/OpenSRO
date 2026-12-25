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
| Pull request rules | no game data, built files, archives or files over 1 MB in any commit; no conflict markers; your own name on every commit |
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

Every commit has to name the person who wrote it as its author, so that you get the credit and
the history can be audited. GitHub credits a commit to the account its author email belongs to,
not to whoever opened the pull request. Set this once in your clone, with an email address
linked to your GitHub account. The `noreply` address on
[your email settings page](https://github.com/settings/emails) keeps the real one private:

    git config user.name "Your name"
    git config user.email "ID+login@users.noreply.github.com"

- **Never commit as `OpenSRO` or `contact@opensro.org`.** That is the project's own name. The
  "Pull request rules" check fails a pull request from a fork that does.
- **Working with an AI tool?** You are still the author. Check the name it commits under, and
  list the tool in a `Co-authored-by:` line if you like.
- **Already committed under another name?** Set the two values above, then in your branch:

      git fetch https://github.com/TheOpenSRO/OpenSRO.git dev
      git rebase FETCH_HEAD --exec 'git commit --amend --no-edit --reset-author'
      git push --force-with-lease

Merged work is also listed in [CONTRIBUTORS.md](CONTRIBUTORS.md).
