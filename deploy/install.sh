#!/bin/bash
# Installs the updater for this checkout and starts its timer.
#
# Run as the user that owns the checkout and can run docker; sudo is used
# only to write the two systemd units. Re-running it is harmless.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd "$here/.." && pwd)
user=$(id -un)

for unit in truesro-update.service truesro-update.timer; do
	sed -e "s|@REPO@|$repo|g" -e "s|@USER@|$user|g" "$here/$unit" |
		sudo tee "/etc/systemd/system/$unit" >/dev/null
done
# The units' names before the rename (round 1320): two updaters must not run on one checkout.
if [ -e /etc/systemd/system/opensro-update.timer ]; then
	sudo systemctl disable --now opensro-update.timer
	sudo rm -f /etc/systemd/system/opensro-update.service /etc/systemd/system/opensro-update.timer
fi
sudo systemctl daemon-reload
sudo systemctl enable --now truesro-update.timer
systemctl list-timers truesro-update.timer --no-pager
