#!/bin/bash
# Makes the test keys and signatures of native/src/core/release_sig.rs with GnuPG, in this folder.
# The private keys live in a temporary folder that is removed at the end.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
GNUPGHOME="$(mktemp -d)"; export GNUPGHOME
trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT
g() { gpg --batch --yes --quiet --pinentry-mode loopback --passphrase '' "$@"; }
fpr() { gpg --list-keys --with-colons "$1" | awk -F: '/^fpr/{print $10; exit}'; }
printf '# release: v9.9.9\n%s  truesro-linux.zip\n' \
  ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25 > SHA3-384SUMS
sign() { local out=$1 key=$2; shift 2; g --armor -u "$key" "$@" -o "$out.sig" SHA3-384SUMS; }
new() { g --quick-gen-key "$1 <$1@example.org>" "$2" "${3:-sign,cert}" "${4:-never}"; }
out() { g --armor --export-options export-minimal --export "$1@example.org" > "$1.asc"; }
new p384 nistp384; new ed25519 ed25519; new rsa3072 rsa3072; new other nistp384
for k in p384 ed25519 rsa3072 other; do out $k; done
for k in p384 ed25519 rsa3072; do sign $k $k@example.org --detach-sign; done
new subkey nistp384 cert; g --quick-add-key "$(fpr subkey@example.org)" ed25519 sign never
out subkey; sign subkey subkey@example.org --detach-sign
sub=$(gpg --list-keys --with-colons subkey@example.org | awk -F: '/^fpr/{n++; if(n==2) print $10}')
printf 'key %s\nrevkey\ny\n0\n\ny\nsave\n' "$sub" | g --command-fd 0 --expert --edit-key subkey@example.org >/dev/null 2>&1
g --armor --export subkey@example.org > subkey_revoked.asc
# A key that was good for one day in 2020, and a signature it made in 2021.
g --faked-system-time 20200101T000000 --quick-gen-key 'expired <expired@example.org>' nistp384 sign,cert 1d
out expired; g --faked-system-time 20200101T120000 --quick-set-expire "$(fpr expired@example.org)" 0
g --faked-system-time 20210101T000000 --armor -u expired@example.org --detach-sign -o expired.sig SHA3-384SUMS
new revoked nistp384; sign revoked revoked@example.org --detach-sign
r="$GNUPGHOME/openpgp-revocs.d/$(fpr revoked@example.org).rev"; sed -i 's/^:---/---/' "$r"; g --import "$r"
g --armor --export revoked@example.org > revoked.asc
sign sha1 rsa3072@example.org --digest-algo SHA1 --allow-weak-digest-algos --detach-sign
sign text p384@example.org --textmode --detach-sign
ls -la ./*.asc ./*.sig
