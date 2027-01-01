#!/bin/bash
# Signs a release that the workflow left as a draft, and publishes it, for the client's update check (round 1322, docs/SIGNED_UPDATES.md).
#   client/tools/sign_release.sh v0.1.911            # makes, checks and uploads both files, publishes
#   DRY_RUN=1 client/tools/sign_release.sh v0.1.911  # leaves them in $OUT, uploads nothing
# A published release cannot be signed: GitHub's immutable releases take no more files.
# Run it where the private key is, never on a build machine: whoever can change a release on
# GitHub must not be able to sign one. It downloads the release's zips, compares each with the
# SHA-256 GitHub lists, writes SHA3-384SUMS (the version and every zip's SHA3-384), signs it, and
# checks the result against the public keys this source tree's client trusts before it uploads.
#   SIGN_KEY   the key (default: git's user.signingkey)
#   SIGN_GPG   the gpg to use (default: git's gpg.program, else gpg)
#   REPO       owner/name (default: the origin remote's)
#   KEYS_DIR   the trusted public keys (default: client/update_keys)
set -euo pipefail
tag="${1:?the version tag, e.g. v0.1.911}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "'$tag' is no version tag" >&2; exit 2; }
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
key="${SIGN_KEY:-$(git -C "$here" config user.signingkey || true)}"
gpg="${SIGN_GPG:-$(git -C "$here" config gpg.program || echo gpg)}"
repo="${REPO:-$(git -C "$here" remote get-url origin | sed -E 's#^.*github\.com[:/]##; s#\.git$##')}"
keys="${KEYS_DIR:-$here/client/update_keys}"
[ -n "$key" ] || { echo "no signing key: set SIGN_KEY" >&2; exit 2; }
out="${OUT:-$(mktemp -d)}"; mkdir -p "$out/zips"; cd "$out"

# By the list: the address by tag knows no drafts.
gh api "repos/$repo/releases?per_page=30" > releases.json
TAG="$tag" python3 -I - > wanted.txt <<'PY'
import json, os, re, sys
found = [r for r in json.load(open("releases.json")) if r["tag_name"] == os.environ["TAG"]]
if len(found) != 1:
    sys.exit(f"{len(found)} releases for {os.environ['TAG']}")
r = found[0]
if not r["draft"] and os.environ.get("DRY_RUN") != "1":
    sys.exit("the release is published already: it takes no more files")
zips = [a for a in r["assets"] if re.fullmatch(r"[a-z0-9-]+\.zip", a["name"])]
if not zips:
    sys.exit("the release has no zip")
for a in zips:
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", a.get("digest") or ""):
        sys.exit(f"{a['name']} has no SHA-256")
    print(a["digest"][7:], "", a["name"])
PY
gh release download "$tag" -R "$repo" -p '*.zip' -D zips --clobber
(cd zips && sha256sum --strict --quiet -c ../wanted.txt)
{
  echo "# release: $tag"
  while read -r _ name; do
    printf '%s  %s\n' "$(openssl dgst -sha3-384 -r "zips/$name" | cut -d' ' -f1)" "$name"
  done < wanted.txt
} > SHA3-384SUMS
rm -f SHA3-384SUMS.asc
"$gpg" --armor --detach-sign --local-user "$key" --output SHA3-384SUMS.asc SHA3-384SUMS

# A release signed with a key the clients do not know would cut them all off.
ring="$(mktemp -d)"; trap 'rm -rf "$ring"' EXIT
gpg --homedir "$ring" --batch --quiet --import "$keys"/*.asc
gpg --homedir "$ring" --batch --trust-model always --verify SHA3-384SUMS.asc SHA3-384SUMS
cat SHA3-384SUMS
[ "${DRY_RUN:-}" = 1 ] && { echo "nothing uploaded; the files are in $out"; exit 0; }
gh release upload "$tag" -R "$repo" --clobber SHA3-384SUMS SHA3-384SUMS.asc
# "Latest" only for the highest version, as the workflow decides it for a fork.
highest="$(git -C "$here" ls-remote --tags --refs origin 'v*' | sed 's#.*refs/tags/##' | sort -V | tail -1)"
latest=false; [ "$highest" = "$tag" ] && latest=true
gh release edit "$tag" -R "$repo" --draft=false --latest="$latest" > /dev/null
gh api "repos/$repo/releases/tags/$tag" | python3 -I -c '
import json, sys
r = json.load(sys.stdin); names = {a["name"] for a in r["assets"]}
sys.exit(0 if not r["draft"] and {"SHA3-384SUMS", "SHA3-384SUMS.asc"} <= names else "the release is not as it should be")'
echo "$tag of $repo is signed and published"
