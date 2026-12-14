#!/bin/bash
# winbox.sh (round 890, OURS): drive Windows test machines from a Linux host over SSH --
# copy a build and the game archives, start the game ON THE DESKTOP with chosen variables,
# arguments and steps, and bring back its log, screenshots, frame times and crash dumps.
#
# Why a scheduled task: an SSH session has no desktop (Windows session 0), so a game started
# from it has no display. winbox runs everything through two scheduled tasks of the signed-in
# user (winbox/setup.ps1): the runner (winbox/runner.ps1, elevated, for PresentMon) and the
# game (not elevated). The machines must sign in to the desktop by themselves.
#
# Nothing about the machines is in this repository. The configuration is a shell file
# (WINBOX_CONF, default ~/.config/opensro/winbox.conf) that sets:
#   WINBOX_HOSTS=/path/to/hosts     lines "name address [tags...]"; # comments
#   WINBOX_KEY=/path/to/private_key
#   WINBOX_USER=user                the machines' signed-in desktop user
#   WINBOX_ROOT='C:\OpenSRO-test'   (optional) the folder on each machine
#   WINBOX_OUT=/var/tmp/winbox      (optional) where runs are brought back to
#   WINBOX_PRESENTMON=/path/PresentMon.exe  (optional) copied by `setup`
#
# Usage: winbox.sh <host|all|tag> <command> [args]
#   setup                      folders, the two tasks, crash dumps (LocalDumps), the tools
#   pk2 <dir>                  copy <dir>/*.pk2 to <root>\pk2 (skips archives of the same size)
#   build <zip> <name>         unpack a release zip (opensro-windows.zip) as <root>\builds\<name>,
#                              its pk2 folder a junction to <root>\pk2
#   run <job-file> [name]      run a job (below) on the desktop, wait, bring the run back to
#                              $WINBOX_OUT/<host>/<name>/ and print its result and summary lines
#   shot [name]                a screenshot of the desktop, brought back
#   stop                       stop the runner and every OpenSRO.exe / PresentMon.exe under <root>
#   ps <script.ps1>            run a PowerShell script over SSH (no desktop) and print its output
#   info                       the graphics adapter, driver and dxdiag's display page (feature
#                              levels, memory), brought back as <name>/dxdiag.txt
#   hosts                      the hosts this selector names
#
# A job file is `key=value` lines (runner.ps1 reads it):
#   include=<file>             another job file's lines, here (relative to this one's folder)
#   @HOST@, @ADDR@, @N@        anywhere in a line: the machine's name, address and place in the
#                              hosts file (1, 2, ...), e.g. a server port per machine: 1793@N@
#   name=<run name>            build=<install under builds\>      args=<game arguments>
#   env=NAME=value             (repeatable) set for the game, e.g. env=OPENSRO_QA_SERVER=host:port
#   override=keep|none|d3d12|vulkan|opengl3   what override.cfg beside the exe says (default keep;
#                              every choice also flushes the log per line, for the stamps)
#   fresh_userdata=1           delete the game's user data first (settings, logs, shader caches)
#   fresh_shader_cache=1       delete only Godot's shader and pipeline caches
#   fresh_driver_cache=1       delete the graphics drivers' per-user shader caches too
#   resolution=1280x720        fullscreen=0|1   (written into settings.cfg's [video] first, and the
#                              settings put back after the run)
#   file=<path>|<text>         (repeatable) write a file under the install first (\n: a new line;
#                              an empty text deletes it), e.g. an override.cfg of one's own
#   seconds=<n> stop_on=<regex>   without steps: run until it exits, the regex matches (+3 s)
#                              or n seconds pass
#   step=<command>             (repeatable, in order) see runner.ps1: wait <s> <regex>, sleep <s>,
#                              mark <text>, shot <name>, desktop <name>, mem <label>,
#                              pm <label> <seconds> (PresentMon), drag <n>, altenter <n>,
#                              maxrestore <n>, keys <SendKeys>, chat <line>, click <x> <y>,
#                              focus, dxdiag, quit
set -u
CONF="${WINBOX_CONF:-$HOME/.config/opensro/winbox.conf}"
[ -f "$CONF" ] && . "$CONF"
: "${WINBOX_HOSTS:?set WINBOX_HOSTS (in $CONF)}" "${WINBOX_KEY:?set WINBOX_KEY}" "${WINBOX_USER:?set WINBOX_USER}"
ROOT="${WINBOX_ROOT:-C:\\OpenSRO-test}"
ROOT_FWD="${ROOT//\\//}"
OUT="${WINBOX_OUT:-/var/tmp/winbox}"
HERE="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$HOME/.ssh/cm"
SSHO=(-i "$WINBOX_KEY" -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30
      -o ControlMaster=auto -o "ControlPath=$HOME/.ssh/cm/winbox-%h" -o ControlPersist=15m)

usage() { sed -n '2,55p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
[ $# -lt 2 ] && usage
SEL=$1; CMD=$2; shift 2

# The hosts a selector names: a name, an address, a tag, or "all".
hosts_of() {
  grep -v '^[[:space:]]*#' "$WINBOX_HOSTS" | awk -v s="$1" 'NF >= 2 { m = (s == "all" || $1 == s || $2 == s); for (i = 3; i <= NF; i++) if ($i == s) m = 1; if (m) print $1, $2 }'
}
# A host's place in the hosts file (1, 2, ...): a job's @N@, so each machine can be given its
# own server port or account.
host_index() { grep -v '^[[:space:]]*#' "$WINBOX_HOSTS" | awk 'NF >= 2 { print $1 }' | grep -n -x -F "$1" | cut -d: -f1; }
# ps1 <address> <script text>: runs PowerShell over SSH (encoded, so no quoting survives to bite).
ps1() {
  local b64; b64=$(printf '%s' "\$ProgressPreference='SilentlyContinue'
$2" | iconv -f utf-8 -t utf-16le | base64 -w0)
  # Errors come back as CLIXML on stderr: keep only their text.
  ssh -n "${SSHO[@]}" "$WINBOX_USER@$1" "powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand $b64" 2>&1 | tr -d '\r' |
    grep -v '^#< CLIXML' | sed -E '/^<Objs /{ s/<S S="Error">([^<]*)<\/S>/\nERROR: \1\n/g; s/_x000D__x000A_//g; s/^<Objs [^\n]*//; }' | grep -v '^<' | grep -v '^$' || true
}
expand_job() {
  local f=$1 depth=$2 l inc
  [ "$depth" -gt 8 ] && { echo "winbox: includes nested too deep at $f" >&2; return; }
  [ -f "$f" ] || { echo "winbox: no job file $f" >&2; return; }
  while IFS= read -r l || [ -n "$l" ]; do
    case "$l" in
      include=/*) expand_job "${l#include=}" $((depth + 1)) ;;
      include=*) expand_job "$(dirname "$f")/${l#include=}" $((depth + 1)) ;;
      *) printf '%s\n' "$l" ;;
    esac
  done < "$f"
}
put() { scp -q "${SSHO[@]}" "$2" "$WINBOX_USER@$1:$3"; }

# One host's command.
one() {
  local name=$1 ip=$2; shift 2
  case "$CMD" in
  setup)
    ps1 "$ip" "New-Item -ItemType Directory -Force '$ROOT\\tools' | Out-Null" >/dev/null
    put "$ip" "$HERE/winbox/runner.ps1" "$ROOT_FWD/tools/runner.ps1"
    put "$ip" "$HERE/winbox/launch.ps1" "$ROOT_FWD/tools/launch.ps1"
    put "$ip" "$HERE/winbox/setup.ps1" "$ROOT_FWD/tools/setup.ps1"
    [ -n "${WINBOX_PRESENTMON:-}" ] && put "$ip" "$WINBOX_PRESENTMON" "$ROOT_FWD/tools/PresentMon.exe"
    ps1 "$ip" "& '$ROOT\\tools\\setup.ps1' -Root '$ROOT'" | sed "s/^/$name: /" ;;
  pk2)
    local dir=${1:?pk2 <dir>} f sz have
    for f in "$dir"/*.pk2 "$dir"/*.PK2; do
      [ -f "$f" ] || continue
      sz=$(stat -c %s "$f")
      have=$(ps1 "$ip" "\$f = Get-Item '$ROOT\\pk2\\$(basename "$f")' -ErrorAction SilentlyContinue; if (\$f) { \$f.Length } else { 0 }" | tail -1)
      if [ "$have" = "$sz" ]; then echo "$name: $(basename "$f") already there"; continue; fi
      put "$ip" "$f" "$ROOT_FWD/pk2/$(basename "$f")" && echo "$name: copied $(basename "$f") ($sz bytes)"
    done ;;
  build)
    local zip=${1:?build <zip> <name>} bname=${2:?build <zip> <name>}
    put "$ip" "$zip" "$ROOT_FWD/zips/$bname.zip"
    ps1 "$ip" "\$ErrorActionPreference = 'Stop'
\$d = '$ROOT\\builds\\$bname'; \$t = '$ROOT\\zips\\$bname.unz'
Get-Process OpenSRO -ErrorAction SilentlyContinue | Where-Object { \$_.Path -like \"\$d\\*\" } | Stop-Process -Force
if (Test-Path \$t) { Remove-Item -Recurse -Force \$t }
# The pk2 junction goes first, on its own: a recursive delete must never follow it into the archives.
\$j = Get-Item \"\$d\\pk2\" -Force -ErrorAction SilentlyContinue
if (\$j -and (\$j.Attributes -band [IO.FileAttributes]::ReparsePoint)) { [IO.Directory]::Delete(\$j.FullName) }
if (Test-Path \$d) {
  if (Get-ChildItem \$d -Recurse -Force -Attributes ReparsePoint -ErrorAction SilentlyContinue) { throw \"\$d holds a junction; not deleting it\" }
  Remove-Item -Recurse -Force \$d
}
Expand-Archive -Path '$ROOT\\zips\\$bname.zip' -DestinationPath \$t
\$top = Get-ChildItem \$t | Select-Object -First 1
if ((Get-ChildItem \$t).Count -eq 1 -and \$top.PSIsContainer) { Move-Item \$top.FullName \$d } else { Move-Item \$t \$d }
if (Test-Path \$t) { Remove-Item -Recurse -Force \$t }
if (Test-Path \"\$d\\pk2\") { Remove-Item -Recurse -Force \"\$d\\pk2\" }
cmd /c mklink /J \"\$d\\pk2\" '$ROOT\\pk2' | Out-Null
\"$name: build $bname ready: \$((Get-ChildItem \$d).Name -join ', ')\"" ;;
  run)
    local job=${1:?run <job-file> [name]} rname=${2:-} tmp
    [ -z "$rname" ] && rname=$(sed -n 's/^name=//p' "$job" | tail -1)
    rname=${rname:-$(basename "$job" .job)}
    # `include=<file>` lines (relative to the including file's folder) are expanded in place,
    # nested up to 8 deep.
    tmp=$(mktemp)
    expand_job "$job" 0 | grep -v '^name=' |
      sed -e "s/@HOST@/$name/g" -e "s/@ADDR@/$ip/g" -e "s/@N@/$(host_index "$name")/g" > "$tmp"
    echo "name=$rname" >> "$tmp"
    put "$ip" "$tmp" "$ROOT_FWD/jobs/current.txt"; rm -f "$tmp"
    ps1 "$ip" "Remove-Item -Recurse -Force '$ROOT\\runs\\$rname' -ErrorAction SilentlyContinue; Start-ScheduledTask -TaskName 'OpenSROTest-Runner'" >/dev/null
    local t0=$SECONDS limit=${WINBOX_RUN_LIMIT:-3600} st=""
    sleep 3
    while [ $((SECONDS - t0)) -lt "$limit" ]; do
      st=$(ps1 "$ip" "if (Test-Path '$ROOT\\runs\\$rname\\done.txt') { 'DONE' } else { (Get-ScheduledTask -TaskName 'OpenSROTest-Runner').State }" | tail -1)
      [ "$st" = DONE ] && break
      [ "$st" = Ready ] && [ $((SECONDS - t0)) -gt 20 ] && { sleep 3; st=$(ps1 "$ip" "if (Test-Path '$ROOT\\runs\\$rname\\done.txt') { 'DONE' } else { 'NOTDONE' }" | tail -1); break; }
      sleep 4
    done
    mkdir -p "$OUT/$name"; rm -rf "${OUT:?}/$name/$rname"
    scp -q -r "${SSHO[@]}" "$WINBOX_USER@$ip:$ROOT_FWD/runs/$rname" "$OUT/$name/" 2>/dev/null
    if [ "$st" != DONE ]; then echo "$name: run $rname did not finish (runner state: $st)"; fi
    if [ -f "$OUT/$name/$rname/result.txt" ]; then
      echo "$name: $rname -> $OUT/$name/$rname: $(tr -d '\r' < "$OUT/$name/$rname/result.txt" | sed '1s/^\xEF\xBB\xBF//' | tr '\n' ' ')"
      tr -d '\r' < "$OUT/$name/$rname/timed.txt" | grep -a -E '\[(pm |mem |drag|altenter|maxrestore|exited|wait timed|the game|TDR|WER)' | sed "s/^/$name:   /"
    fi ;;
  shot)
    local sname=${1:-desktop} tmp
    tmp=$(mktemp); printf 'build=\nstep=desktop %s\n' "$sname" > "$tmp"
    CMD=run one "$name" "$ip" "$tmp" "shot-$sname"; rm -f "$tmp" ;;
  info)
    local tmp
    ps1 "$ip" "Get-CimInstance Win32_VideoController | ForEach-Object { \"$name: gpu=\$(\$_.Name) driver=\$(\$_.DriverVersion) date=\$(\$_.DriverDate.ToString('yyyy-MM-dd')) mode=\$(\$_.CurrentHorizontalResolution)x\$(\$_.CurrentVerticalResolution)@\$(\$_.CurrentRefreshRate)\" }
\$cs = Get-CimInstance Win32_ComputerSystem; \"$name: ram_gb=\$([math]::Round(\$cs.TotalPhysicalMemory/1GB,1)) cpu=\$((Get-CimInstance Win32_Processor | Select-Object -First 1).Name.Trim())\"
\$os = Get-CimInstance Win32_OperatingSystem; \"$name: os=\$(\$os.Caption) \$(\$os.BuildNumber)\""
    tmp=$(mktemp); printf 'build=\nstep=dxdiag\n' > "$tmp"
    CMD=run one "$name" "$ip" "$tmp" "info" >/dev/null; rm -f "$tmp"
    if [ -f "$OUT/$name/info/dxdiag.txt" ]; then
      if [ "$(head -c2 "$OUT/$name/info/dxdiag.txt" | od -An -tx1 | tr -d ' ')" = fffe ]; then
        iconv -f utf-16le -t utf-8 "$OUT/$name/info/dxdiag.txt" | tr -d '\r' > "$OUT/$name/info/dxdiag.utf8.txt"
      else tr -d '\r' < "$OUT/$name/info/dxdiag.txt" > "$OUT/$name/info/dxdiag.utf8.txt"; fi
      awk '/^Display Devices/ { f = 1 } /^Sound Devices/ { f = 0 } f || /DirectX Version:/' "$OUT/$name/info/dxdiag.utf8.txt" |
        grep -E '^ *(Card name|Driver Version|Feature Levels|Display Memory|Dedicated Memory|Shared Memory|Current Mode|Driver Model|DDI Version|DirectX Version):' | sed "s/^ */$name: /"
    else echo "$name: no dxdiag.txt"; fi ;;
  stop)
    ps1 "$ip" "Stop-ScheduledTask -TaskName 'OpenSROTest-Runner' -ErrorAction SilentlyContinue
Get-Process OpenSRO, PresentMon -ErrorAction SilentlyContinue | Where-Object { \$_.Path -like '$ROOT\\*' } | ForEach-Object { Stop-Process -Id \$_.Id -Force; \"$name: stopped \$(\$_.ProcessName) \$(\$_.Id)\" }" ;;
  ps)
    local f=${1:?ps <script.ps1>}
    ps1 "$ip" "$(cat "$f")" | sed "s/^/$name: /" ;;
  hosts) echo "$name $ip" ;;
  *) usage ;;
  esac
}

mapfile -t TARGETS < <(hosts_of "$SEL")
[ ${#TARGETS[@]} -eq 0 ] && { echo "winbox: no host matches '$SEL' in $WINBOX_HOSTS" >&2; exit 1; }
if [ ${#TARGETS[@]} -eq 1 ]; then
  read -r n a <<< "${TARGETS[0]}"; one "$n" "$a" "$@"
else
  # Several hosts: in parallel, each one's output kept together.
  tmpd=$(mktemp -d)
  for t in "${TARGETS[@]}"; do read -r n a <<< "$t"; ( one "$n" "$a" "$@" > "$tmpd/$n.out" 2>&1 ) & done
  wait
  for t in "${TARGETS[@]}"; do read -r n a <<< "$t"; cat "$tmpd/$n.out"; done
  rm -rf "$tmpd"
fi
