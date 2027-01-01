# Signed updates

Round 1322, OURS. Before the client offers and installs an update, it checks that somebody it trusts
signed it. HTTPS and the SHA-256 in the update file (since round 668) show that the download is the
one the website names; only the signature shows that the project made it, whoever controls the
website, its redirects or the repository.

## What a release carries

Beside its zips:

| File | What it is |
|---|---|
| `SHA3-384SUMS` | `# release: v0.1.911`, then one line for each zip: its SHA3-384, two spaces, its name |
| `SHA3-384SUMS.asc` | GnuPG's detached signature over that file (`gpg --armor --detach-sign`) |

The client, at its start (`client/scripts/update/update_trust.gd`, `auto_updater.gd`):

1. finds a newer version in the update file;
2. fetches both files and checks the signature with the keys it trusts;
3. checks that the signed file is for exactly that version, and takes the zip's SHA3-384 from it. An old
   release with its old, good signature can therefore not be handed out as a new one;
4. only now offers the update. After the download it compares the zip's SHA-256 and SHA3-384, and
   deletes a file that differs before anything is unpacked.

If a step fails, the update is not offered or not installed, the log says why (`TrueSRO: update check
failed (...)`), and the game starts as it is.

**What it does not cover.** A client up to v0.1.910 knows nothing of the signature and updates as before.
Somebody who controls the website can still hold an update back. Whoever can change files in the
game's own folder can change the keys and the client too.

## Settings

Nothing is fixed in the code. A project that builds its own client sets these in
`client/project.godot`, under `[truesro]`:

| Setting | Meaning | TrueSRO's value |
|---|---|---|
| `updates/url` | where the client asks for updates; empty: never | `https://opensro.org/updates/client.json` |
| `updates/verify` | whether an update must be signed | `true` |
| `updates/keys` | the folder with the trusted public keys, `*.asc` | `res://update_keys` |

An operator who hands out a client changes the same without a build, in the client's `setting/` folder:

```yaml
# setting/config.yaml
updates:
  url: https://example.org/updates/client.json   # https only
  verify: true                                   # false: install without a signature check
```

and puts public keys into `setting/update_keys/*.asc`. When that folder has a key, **only** its keys
count; to trust the project's as well, copy `client/update_keys/truesro.asc` there too.

With `verify: false` the client works as it did before: the SHA-256 in the update file is still
compared. The log says at each update that no signature was checked.

The file at `updates/url` has the shape of GitHub's "latest release" answer, so a project on GitHub
can use `https://api.github.com/repos/OWNER/NAME/releases/latest` directly.

## Signing a release

The release workflow leaves the release as a draft. On the machine that holds the private key:

    client/tools/sign_release.sh v0.1.911

It downloads the zips, compares them with the SHA-256 GitHub lists, writes and signs the checksum file,
checks the signature against `client/update_keys`, uploads both files and publishes the release. The order
matters: GitHub's immutable releases take no file once published. `DRY_RUN=1` uploads nothing. `SIGN_KEY`, `REPO` and `KEYS_DIR` choose another key, repository and key folder.

A fork that does not sign sets the repository variable `UNSIGNED_RELEASES` to `true`; its workflow then
publishes by itself.

Never give a build machine or GitHub the private key. The signature is worth something because
whoever can change a release cannot sign one. The website offers a release only once it has both files.

By hand, without the client:

    gpg --import client/update_keys/truesro.asc
    gpg --verify SHA3-384SUMS.asc SHA3-384SUMS
    openssl dgst -sha3-384 truesro-linux.zip      # compare with the line in SHA3-384SUMS

## Keys

TrueSRO's key is `EBE6 DBA1 9FFA 2E65 DFCA  BEE6 8137 272D 52E3 BB04` (`contact@truesro.com`, NIST P-384).
Any kind of key that signs in GnuPG works: RSA, Ed25519, the NIST curves, or a subkey of one. The
signature must use SHA-256 or better. A revoked key, one that had expired when it signed, and one that is not meant for
signing are refused; the computer's own clock is not asked.

**Changing the key.** Clients know only the keys they were built with. Put the new key beside the old
one in `client/update_keys`, release that version **signed with the old key**, and sign with the new one
once players have it. Remove the old key a good while later: a client from before the change can only
update through a release its own keys accept. For the same reason give a release key no expiry date, and
keep a copy of the private key somewhere safe: without it, installed clients refuse every update.
