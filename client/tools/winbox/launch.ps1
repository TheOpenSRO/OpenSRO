# winbox launcher (round 890, OURS): the scheduled task "OpenSROTest-Game" runs this in the
# signed-in user's desktop session WITHOUT elevation, so the game starts as a player's would.
# runner.ps1 writes <root>\jobs\launch.txt first: `exe=`, `args=` and `env=NAME=value` lines.
$ProgressPreference = 'SilentlyContinue'
$Root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
$exe = ''; $argLine = ''
foreach ($raw in [IO.File]::ReadAllLines((Join-Path $Root 'jobs\launch.txt'))) {
  $k, $v = $raw -split '=', 2
  switch ($k) {
    'exe' { $exe = $v }
    'args' { $argLine = $v }
    'env' { $n, $val = $v -split '=', 2; Set-Item "env:$n" $val }
  }
}
$list = @($argLine -split ' ' | Where-Object { $_ })
if ($list.Count -gt 0) { Start-Process -FilePath $exe -ArgumentList $list -WorkingDirectory (Split-Path $exe) }
else { Start-Process -FilePath $exe -WorkingDirectory (Split-Path $exe) }
