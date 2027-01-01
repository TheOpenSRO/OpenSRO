#!/bin/bash
# What deploy/update.sh takes and what it leaves, on throwaway repositories and
# with throwaway keys. Docker and the waiting are stood in for.
#   deploy/update_test.sh
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
work=$(mktemp -d)
trap 'kill "${web:-}" 2>/dev/null || true; rm -rf "$work"' EXIT
export HOME=$work GIT_CONFIG_NOSYSTEM=1
mkdir "$work/bin"
for name in docker sleep; do printf '#!/bin/sh\nexit 0\n' >"$work/bin/$name"; done
chmod +x "$work"/bin/*
git config --global user.name Test && git config --global user.email test@example.org
git config --global init.defaultBranch dev && git config --global advice.detachedHead false

key() { # a key of this name; its fingerprint
	mkdir -m 700 "$work/$1"
	gpg --homedir "$work/$1" --batch --quiet --passphrase '' --quick-generate-key "$1 <$1@example.org>" ed25519 sign never 2>/dev/null
	gpg --homedir "$work/$1" --list-keys --with-colons | sed -n 's/^fpr:*\([0-9A-F]*\):$/\1/p' | head -1
}
ours=$(key ours) other=$(key other) next=$(key next)

commit() { # <who or nobody> <text>
	cd "$work/origin"
	echo "$2" >file && git add -A
	if [ "$1" = nobody ]; then git commit -qm "$2"; else
		local id=${!1}
		GNUPGHOME=$work/$1 git -c user.signingkey="$id" commit -qS -m "$2"
	fi
}
mkdir -p "$work/origin/keys" && git -C "$work/origin" init -q
gpg --homedir "$work/ours" --armor --export >"$work/origin/keys/ours.asc"
commit ours one
git clone -q "$work/origin" "$work/server"

python3 - "$work/port" <<'PY' &
import socket, sys
s = socket.create_server(("127.0.0.1", 0))
open(sys.argv[1], "w").write(str(s.getsockname()[1]))
while True:
    s.accept()[0].close()
PY
web=$!
until [ -s "$work/port" ]; do command sleep 0.1; done

update() { REPO=$work/server SOURCE=$work/origin PORT=$(cat "$work/port") PATH=$work/bin:$PATH "$here/update.sh" >"$work/said" 2>&1; }
at() { git -C "$work/server" log -1 --format=%s; }
failed=0
check() { # <what> <expected commit> <yes or no: whether update.sh is content>
	local did=yes
	update || did=no
	if [ "$(at)" = "$2" ] && [ "$did" = "$3" ]; then echo "ok: $1"; else
		echo "NOT OK: $1: at '$(at)', content: $did"; cat "$work/said"; failed=1
	fi
}

export UPDATE_KEYS=$work/server/keys
check "nothing new is nothing to do" one yes
commit ours two
check "a signed commit is taken" two yes
commit nobody three
check "one without a signature is not" two no
commit other four
check "one by a stranger is not" two no
gpg --homedir "$work/other" --armor --export >"$work/origin/keys/other.asc"
commit other five
check "a stranger cannot bring the key along" two no
commit ours six
check "a signed one that follows is taken, with all before it" six yes
gpg --homedir "$work/next" --armor --export >"$work/origin/keys/next.asc"
git -C "$work/origin" rm -q keys/other.asc
commit ours seven
check "the old key hands over to a new one" seven yes
commit next eight
check "which is good from then on" eight yes
UPDATE_KEYS=$work/none
commit ours nine
check "without any key nothing is taken" eight no
UPDATE_KEYS=
commit nobody ten
check "turned off, everything is" ten yes
exit $failed
