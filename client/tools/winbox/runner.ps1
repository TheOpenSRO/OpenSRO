# winbox runner (round 890, OURS): runs ONE job on a Windows test machine's desktop.
#
# Started by winbox.sh through the scheduled task "OpenSROTest-Runner" (the signed-in
# user, interactive, highest privileges -- PresentMon's ETW session needs them), so it
# runs in the desktop session: it can see the game's window, take real screenshots and
# move the real mouse. The game itself is started through a second task,
# "OpenSROTest-Game" (the same user, interactive, NOT elevated), so it runs as a
# player's would.
#
# The job is a text file of `key=value` lines (winbox.sh documents them; client/tools/
# README.md, "Windows test machines"). It writes everything into <root>\runs\<name>\:
#   timed.txt   every line of the game's log, stamped with the ms since the start
#               (and the runner's own notes in [brackets])
#   game.log    the game's log file as it was at the end
#   result.txt  how the run ended (exit code, crashed or not, the dumps it left)
#   *.png       screenshots (`shot` the game's client area, `desktop` the screen)
#   pm_*.csv    PresentMon's per-frame records, pm_*.txt their summary
#   mem.txt     memory samples (`mem` steps)
#   dumps\      crash dumps written during the run
#   done.txt    last, so the caller knows the folder is complete
param([string]$Job = '')
$ErrorActionPreference = 'Continue'
$ProgressPreference = 'SilentlyContinue'
$Root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
if ($Job -eq '') { $Job = Join-Path $Root 'jobs\current.txt' }

Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Windows.Forms
if (-not ('WbU' -as [type])) {
Add-Type -ReferencedAssemblies System.Drawing @'
using System; using System.Runtime.InteropServices;
public static class WbU {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool ClientToScreen(IntPtr h, ref System.Drawing.Point p);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint dx, uint dy, uint d, UIntPtr e);
  [DllImport("user32.dll")] public static extern void keybd_event(byte vk, byte scan, uint f, UIntPtr e);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool IsZoomed(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
}
'@
}
[WbU]::SetProcessDPIAware() | Out-Null

# --- the job ---------------------------------------------------------------------------
$J = @{ name = 'run'; build = ''; args = ''; seconds = '120'; override = 'keep'; fresh_userdata = '0';
        fresh_driver_cache = '0'; fresh_shader_cache = '0'; resolution = ''; fullscreen = ''; stop_on = '' }
$EnvList = New-Object System.Collections.Generic.List[string]
$Steps = New-Object System.Collections.Generic.List[string]
$Files = New-Object System.Collections.Generic.List[string]
foreach ($raw in [IO.File]::ReadAllLines($Job)) {
  $l = $raw.Trim()
  if ($l -eq '' -or $l.StartsWith('#')) { continue }
  $k, $v = $l -split '=', 2
  switch ($k) { 'env' { $EnvList.Add($v) } 'step' { $Steps.Add($v) } 'file' { $Files.Add($v) } default { $J[$k] = $v } }
}
$Name = $J.name
$RunDir = Join-Path $Root "runs\$Name"
if (Test-Path $RunDir) { Remove-Item -Recurse -Force $RunDir }
New-Item -ItemType Directory -Force $RunDir | Out-Null
$Out = New-Object System.Collections.Generic.List[string]
$Sw = [Diagnostics.Stopwatch]::StartNew()
function Note([string]$t) { $Out.Add(('' + $Sw.ElapsedMilliseconds).PadLeft(7) + " [$t]") }
Note "runner: job $Name on $env:COMPUTERNAME, build '$($J.build)'"

$UserData = Join-Path $env:APPDATA 'Godot\app_userdata\OpenSRO'
$LogPath = Join-Path $UserData 'logs\opensro.log'

# --- preparing the install and the user data --------------------------------------------
$Exe = ''
if ($J.build -ne '') {
  $Exe = Join-Path $Root "builds\$($J.build)\OpenSRO.exe"
  if (-not (Test-Path $Exe)) { Note "no build at $Exe"; $J.build = '' }
}
if ($J.fresh_userdata -eq '1' -and (Test-Path $UserData)) { Remove-Item -Recurse -Force $UserData; Note 'user data removed (a first start)' }
if ($J.fresh_shader_cache -eq '1') {
  foreach ($d in 'shader_cache', 'vulkan', 'd3d12') { $p = Join-Path $UserData $d; if (Test-Path $p) { Remove-Item -Recurse -Force $p; Note "removed user://$d" } }
}
if ($J.fresh_driver_cache -eq '1') {
  # The graphics drivers' own shader and pipeline caches (per user): what a first start on
  # a machine that never ran the game finds. Only these known cache folders.
  # Intel's and part of AMD's live under LocalLow (MEASURED, round 890).
  $low = Join-Path $env:USERPROFILE 'AppData\LocalLow'
  foreach ($base in $env:LOCALAPPDATA, $low) {
    foreach ($d in 'D3DSCache', 'Intel\ShaderCache', 'AMD\DxCache', 'AMD\DxcCache', 'AMD\VkCache', 'AMD\GLCache', 'NVIDIA\DXCache', 'NVIDIA\GLCache') {
      $p = Join-Path $base $d
      if (Test-Path $p) { Remove-Item -Recurse -Force $p -ErrorAction SilentlyContinue; Note "driver cache cleared: $p" }
    }
  }
}
# A ConfigFile key (Godot's settings.cfg / override.cfg format), set in place.
function Set-CfgKey([string]$Path, [string]$Section, [string]$Key, [string]$Value) {
  $lines = New-Object System.Collections.Generic.List[string]
  if (Test-Path $Path) { foreach ($x in [IO.File]::ReadAllLines($Path)) { $lines.Add($x) } }
  $sec = -1; $end = $lines.Count
  for ($i = 0; $i -lt $lines.Count; $i++) {
    if ($lines[$i].Trim() -eq "[$Section]") { $sec = $i; continue }
    if ($sec -ge 0 -and $i -gt $sec -and $lines[$i].Trim().StartsWith('[')) { $end = $i; break }
  }
  if ($sec -lt 0) { if ($lines.Count -gt 0) { $lines.Add('') }; $lines.Add("[$Section]"); $lines.Add(''); $lines.Add("$Key=$Value") }
  else {
    $done = $false
    for ($i = $sec + 1; $i -lt $end; $i++) { if ($lines[$i] -match "^$([regex]::Escape($Key))=") { $lines[$i] = "$Key=$Value"; $done = $true; break } }
    if (-not $done) { $lines.Insert($end, "$Key=$Value") }
  }
  New-Item -ItemType Directory -Force (Split-Path $Path) | Out-Null
  [IO.File]::WriteAllLines($Path, $lines)
}
if ($J.build -ne '') {
  $Ovr = Join-Path (Split-Path $Exe) 'override.cfg'
  # override=keep leaves the file; any other value writes it whole. The log is flushed per
  # line in every case (`run/flush_stdout_on_print`), or the stamps would trail the game.
  $ovText = $null
  switch ($J.override) {
    'keep'    { }
    'none'    { $ovText = "[application]`r`n`r`nrun/flush_stdout_on_print=true`r`n" }
    'd3d12'   { $ovText = "[application]`r`n`r`nrun/flush_stdout_on_print=true`r`n`r`n[rendering]`r`n`r`nrendering_device/driver.windows=`"d3d12`"`r`n" }
    'vulkan'  { $ovText = "[application]`r`n`r`nrun/flush_stdout_on_print=true`r`n`r`n[rendering]`r`n`r`nrendering_device/driver.windows=`"vulkan`"`r`n" }
    # What the Option window's Renderer row writes for Compatibility (RendererChoice.choose).
    'opengl3' { $ovText = "[application]`r`n`r`nrun/flush_stdout_on_print=true`r`n`r`n[rendering]`r`n`r`nrenderer/rendering_method=`"gl_compatibility`"`r`ndriver/threads/thread_model=1`r`n" }
    default   { Note "unknown override '$($J.override)' -- left as it is" }
  }
  if ($ovText -ne $null) { [IO.File]::WriteAllText($Ovr, $ovText) }
  if ($J.override -eq 'keep' -and -not (Test-Path $Ovr)) { [IO.File]::WriteAllText($Ovr, "[application]`r`n`r`nrun/flush_stdout_on_print=true`r`n") }
  if (Test-Path $Ovr) { Copy-Item $Ovr (Join-Path $RunDir 'override.cfg') }
  # file=<path under the install>|<text, \n for a new line>; an empty text deletes the file.
  foreach ($f in $Files) {
    $rel, $text = $f -split '\|', 2
    $fp = Join-Path (Split-Path $Exe) $rel
    if ($text -eq '' -or $text -eq $null) { Remove-Item $fp -ErrorAction SilentlyContinue; Note "file $rel removed" }
    else { New-Item -ItemType Directory -Force (Split-Path $fp) | Out-Null; [IO.File]::WriteAllText($fp, ($text -replace '\\n', "`r`n") + "`r`n"); Note "file $rel written" }
  }
  $Settings = Join-Path $UserData 'settings.cfg'
  # The game keeps these in its own settings, so the run's values are put back afterwards
  # (MEASURED, round 890: a fullscreen=1 run left every later run on that machine full screen).
  $SettingsBackup = $null
  if ($J.resolution -ne '' -or $J.fullscreen -ne '') {
    $SettingsBackup = Join-Path $RunDir 'settings.cfg.before'
    if (Test-Path $Settings) { Copy-Item $Settings $SettingsBackup } else { $SettingsBackup = '' }
  }
  if ($J.resolution -ne '') { Set-CfgKey $Settings 'video' 'resolution' ('"' + $J.resolution + '"'); Note "settings: resolution $($J.resolution)" }
  if ($J.fullscreen -ne '') { Set-CfgKey $Settings 'video' 'fullscreen' $(if ($J.fullscreen -eq '1') { 'true' } else { 'false' }); Note "settings: fullscreen $($J.fullscreen)" }
}

# --- starting the game through the non-elevated task ------------------------------------
$P = $null; $H = [IntPtr]::Zero; $WinAt = -1; $LogPos = 0; $Partial = ''; $Exited = $false; $Lines = New-Object System.Collections.Generic.List[string]
$DumpDirs = @((Join-Path $Root 'dumps'), (Join-Path $env:LOCALAPPDATA 'CrashDumps'))
$T0 = Get-Date
if ($J.build -ne '') {
  # A game left over from an earlier run (one that took longer to start than its runner waited)
  # would write the same log: stopped first.
  Get-Process OpenSRO -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$Root\*" } | ForEach-Object {
    Stop-Process -Id $_.Id -Force; Note "stopped a game left running from an earlier run (pid $($_.Id))"; Start-Sleep -Milliseconds 500 }
  if (Test-Path $LogPath) { $LogPos = (Get-Item $LogPath).Length }
  $launch = @("exe=$Exe", "args=$($J.args)") + ($EnvList | ForEach-Object { "env=$_" })
  [IO.File]::WriteAllLines((Join-Path $Root 'jobs\launch.txt'), [string[]]$launch)
  $others = @(Get-Process OpenSRO -ErrorAction SilentlyContinue | ForEach-Object { $_.Id })
  $Sw.Restart()
  Start-ScheduledTask -TaskName 'OpenSROTest-Game'
  Note "launched: $Exe $($J.args) [$($EnvList -join ' ')]"
  for ($i = 0; $i -lt 1200 -and $P -eq $null; $i++) {
    Start-Sleep -Milliseconds 50
    $P = Get-Process OpenSRO -ErrorAction SilentlyContinue | Where-Object { $others -notcontains $_.Id -and $_.Path -eq $Exe } | Select-Object -First 1
  }
  # The handle is opened now, so the exit code can still be read after the process is gone.
  if ($P -eq $null) { Note 'the game did not start within 60 s' } else { $null = $P.Handle; Note "pid $($P.Id), started at $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss.fff') local time" }
} else {
  # No game (a job of desktop steps alone, as `info`'s): an older log is not this run's.
  if (Test-Path $LogPath) { $LogPos = (Get-Item $LogPath).Length }
  Note 'no build= in the job: no game started'
}
$Stopped = $false; $ExitCode = ''

# Reads the game's log since the start, stamping each new line.
function Pump {
  if ($P -ne $null -and -not $script:Exited) {
    $P.Refresh()
    if ($script:WinAt -lt 0 -and $P.MainWindowHandle -ne 0) { $script:WinAt = $Sw.ElapsedMilliseconds; $script:H = $P.MainWindowHandle; Note 'window appeared' }
    elseif ($P.MainWindowHandle -ne 0) { $script:H = $P.MainWindowHandle }
    if ($P.HasExited) {
      $script:Exited = $true
      $c = $null; try { $c = $P.ExitCode } catch { }
      $script:ExitCode = if ($c -ne $null) { '0x{0:X8}' -f $c } else { '?' }
      Note "exited, code $($script:ExitCode)$(if ($script:Stopped) { ' (stopped by the runner)' } else { '' })"
    }
  }
  if (-not (Test-Path $LogPath)) { return }
  try {
    $fs = [IO.File]::Open($LogPath, 'Open', 'Read', 'ReadWrite,Delete')
    if ($fs.Length -lt $script:LogPos) { $script:LogPos = 0 }
    $fs.Seek($script:LogPos, 'Begin') | Out-Null
    $sr = New-Object IO.StreamReader($fs); $txt = $sr.ReadToEnd(); $script:LogPos = $fs.Position; $sr.Close()
    if ($txt) {
      $txt = $script:Partial + $txt; $ls = $txt -split "`n"; $script:Partial = $ls[-1]
      for ($i = 0; $i -lt $ls.Count - 1; $i++) {
        $line = $ls[$i].TrimEnd(); $script:Lines.Add($line)
        $Out.Add(('' + $Sw.ElapsedMilliseconds).PadLeft(7) + ' ' + $line)
      }
    }
  } catch { }
}
function Wait-Ms([int]$ms) { $end = $Sw.ElapsedMilliseconds + $ms; while ($Sw.ElapsedMilliseconds -lt $end) { Start-Sleep -Milliseconds 100; Pump } }
function Focus-Game {
  if ($H -eq [IntPtr]::Zero -or [WbU]::GetForegroundWindow() -eq $H) { return }
  [WbU]::SetForegroundWindow($H) | Out-Null; Start-Sleep -Milliseconds 100
  if ([WbU]::GetForegroundWindow() -eq $H) { return }
  # Windows lets a process that just sent input take the foreground: a tap of F24, which no
  # screen of the game reads (an Alt tap skips the title intro, as any key does).
  [WbU]::keybd_event(0x87, 0, 0, [UIntPtr]::Zero); [WbU]::keybd_event(0x87, 0, 2, [UIntPtr]::Zero)
  [WbU]::SetForegroundWindow($H) | Out-Null; Start-Sleep -Milliseconds 150
  if ([WbU]::GetForegroundWindow() -ne $H) { Note 'focus: the game window is not in front' }
}
function Save-Shot([string]$file, [bool]$client) {
  try {
    if ($client -and $H -ne [IntPtr]::Zero) {
      # No focus change here (it would take a key): the screen as it is.
      if ([WbU]::GetForegroundWindow() -ne $H) { Note "shot $file`: the game window is not in front" }
      $rc = New-Object WbU+RECT; [WbU]::GetClientRect($H, [ref]$rc) | Out-Null
      $pt = New-Object System.Drawing.Point 0, 0; [WbU]::ClientToScreen($H, [ref]$pt) | Out-Null
      $w = $rc.R; $h2 = $rc.B
    } else {
      $b = [System.Windows.Forms.SystemInformation]::VirtualScreen
      $pt = New-Object System.Drawing.Point $b.X, $b.Y; $w = $b.Width; $h2 = $b.Height
    }
    if ($w -le 0 -or $h2 -le 0) { Note "shot $file skipped: empty area"; return }
    $bmp = New-Object System.Drawing.Bitmap $w, $h2
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($pt, (New-Object System.Drawing.Point 0, 0), $bmp.Size)
    $bmp.Save((Join-Path $RunDir $file), [System.Drawing.Imaging.ImageFormat]::Png); $g.Dispose(); $bmp.Dispose()
    Note "screenshot $file (${w}x${h2})"
  } catch { Note "screenshot $file failed: $($_.Exception.Message)" }
}
function Get-Mem([string]$label) {
  if ($P -eq $null -or $Exited) { Note "mem $label skipped: no game"; return }
  $P.Refresh()
  $ws = [math]::Round($P.WorkingSet64 / 1MB); $pv = [math]::Round($P.PrivateMemorySize64 / 1MB); $pk = [math]::Round($P.PeakWorkingSet64 / 1MB)
  $ded = -1; $sh = -1
  try {
    $c = Get-Counter -Counter "\GPU Process Memory(pid_$($P.Id)_*)\Dedicated Usage", "\GPU Process Memory(pid_$($P.Id)_*)\Shared Usage" -ErrorAction Stop
    $ded = [math]::Round((($c.CounterSamples | Where-Object { $_.Path -like '*dedicated usage' } | Measure-Object CookedValue -Sum).Sum) / 1MB)
    $sh = [math]::Round((($c.CounterSamples | Where-Object { $_.Path -like '*shared usage' } | Measure-Object CookedValue -Sum).Sum) / 1MB)
  } catch { }
  # The CPU's clock against its base (100 = base, above = boost, well below under load =
  # throttled) and the machine's 3D engine busy share, over one second.
  $perf = -1; $gpu3d = -1
  try {
    $c = Get-Counter -Counter '\Processor Information(_Total)\% Processor Performance', '\GPU Engine(*engtype_3D)\Utilization Percentage' -SampleInterval 1 -MaxSamples 1 -ErrorAction Stop
    $perf = [math]::Round((($c.CounterSamples | Where-Object { $_.Path -like '*processor performance' } | Select-Object -First 1).CookedValue))
    $gpu3d = [math]::Round((($c.CounterSamples | Where-Object { $_.Path -like '*utilization percentage' } | Measure-Object CookedValue -Sum).Sum))
  } catch { }
  $line = "$label t_ms=$($Sw.ElapsedMilliseconds) working_set_mb=$ws peak_ws_mb=$pk private_mb=$pv gpu_dedicated_mb=$ded gpu_shared_mb=$sh cpu_perf_pct=$perf gpu_3d_pct=$gpu3d"
  Add-Content -Path (Join-Path $RunDir 'mem.txt') -Value $line
  Note "mem $line"
}
# PresentMon for `secs` seconds on the game's process: every presented frame.
function Run-PresentMon([string]$label, [int]$secs) {
  $pm = Join-Path $Root 'tools\PresentMon.exe'
  if (-not (Test-Path $pm)) { Note 'no tools\PresentMon.exe'; return }
  if ($P -eq $null -or $Exited) { Note "pm $label skipped: no game"; return }
  $csv = Join-Path $RunDir "pm_$label.csv"
  # Up to two tries: PresentMon sometimes ends at once without a file (MEASURED, round 890: 5 of
  # 14 captures); its own output is kept beside the csv.
  for ($try = 1; $try -le 2 -and -not (Test-Path $csv); $try++) {
    $a = @('--process_id', $P.Id, '--output_file', "`"$csv`"", '--timed', $secs, '--terminate_after_timed', '--v1_metrics',
           '--no_console_stats', '--stop_existing_session', '--session_name', "OpenSROTestPM$try")
    Note "pm $label start ($secs s)$(if ($try -gt 1) { ', again' })"
    $pmp = Start-Process -FilePath $pm -ArgumentList $a -WindowStyle Hidden -PassThru `
      -RedirectStandardOutput (Join-Path $RunDir "pm_$label.out$try.txt") -RedirectStandardError (Join-Path $RunDir "pm_$label.err$try.txt")
    $end = $Sw.ElapsedMilliseconds + ($secs + 15) * 1000
    while (-not $pmp.HasExited -and $Sw.ElapsedMilliseconds -lt $end) { Start-Sleep -Milliseconds 200; Pump; $pmp.Refresh() }
    if (-not $pmp.HasExited) { Stop-Process -Id $pmp.Id -Force -ErrorAction SilentlyContinue; Note "pm ${label}: PresentMon did not stop by itself" }
    if (-not (Test-Path $csv)) {
      $why = (Get-Content (Join-Path $RunDir "pm_$label.err$try.txt"), (Join-Path $RunDir "pm_$label.out$try.txt") -ErrorAction SilentlyContinue | Where-Object { $_.Trim() -ne '' } | Select-Object -First 2) -join ' / '
      Note "pm ${label}: no csv (exit $($pmp.ExitCode)) $why"
      if ($Exited) { return }
    }
  }
  if (-not (Test-Path $csv)) { return }
  $rows = Import-Csv $csv
  $col = @('MsBetweenPresents', 'msBetweenPresents', 'FrameTime') | Where-Object { $rows.Count -gt 0 -and $rows[0].PSObject.Properties.Name -contains $_ } | Select-Object -First 1
  if (-not $col) { Note "pm ${label}: no frame-time column"; return }
  $v = @($rows | ForEach-Object { [double]$_.$col } | Where-Object { $_ -gt 0 })
  if ($v.Count -lt 2) { Note "pm ${label}: $($v.Count) frame(s)"; return }
  $s = $v | Sort-Object
  $mean = ($v | Measure-Object -Average).Average
  $p = { param($q) $s[[math]::Min($s.Count - 1, [int][math]::Floor($q * ($s.Count - 1)))] }
  $line = 'pm {0} frames={1} mean_ms={2:N2} p50_ms={3:N2} p95_ms={4:N2} p99_ms={5:N2} worst_ms={6:N2} fps={7:N1} column={8}' -f `
    $label, $v.Count, $mean, (& $p 0.5), (& $p 0.95), (& $p 0.99), $s[-1], (1000.0 / $mean), $col
  $mode = ($rows | Group-Object PresentMode | Sort-Object Count -Descending | Select-Object -First 1).Name
  $line += " present_mode=$($mode -replace ' ', '_') runtime=$(($rows | Select-Object -First 1).Runtime)"
  Set-Content -Path (Join-Path $RunDir "pm_$label.txt") -Value $line
  Note $line
}
function Drag-Edges([int]$n) {
  # The modal sizing loop on the window's real bottom-right corner (round 889's method):
  # SetWindowPos does not reproduce the crash; a pointer held on the frame does.
  $moves = 0
  for ($k = 0; $k -lt $n -and -not $Exited; $k++) {
    Focus-Game
    $r = New-Object WbU+RECT; [WbU]::GetWindowRect($H, [ref]$r) | Out-Null
    $x = $r.R - 4; $y = $r.B - 4
    [WbU]::SetCursorPos($x, $y) | Out-Null; Start-Sleep -Milliseconds 120
    [WbU]::mouse_event(0x0002, 0, 0, 0, [UIntPtr]::Zero)
    for ($s = 0; $s -lt 60; $s++) {
      $dx = [int](250 * [Math]::Sin(($s + $k * 13) / 6.0)); $dy = [int](160 * [Math]::Cos(($s + $k * 7) / 5.0))
      [WbU]::SetCursorPos($x + $dx, $y + $dy) | Out-Null; $moves++
      Start-Sleep -Milliseconds 12
      if ($s % 10 -eq 0) { Pump; if ($Exited) { break } }
    }
    [WbU]::mouse_event(0x0004, 0, 0, 0, [UIntPtr]::Zero)
    Wait-Ms 300
  }
  if ($Exited) { Note "drag: the game EXITED during drag $k ($moves moves)" } else { Note "drag: survived $n drags ($moves moves)" }
}
function Alt-Enter([int]$n) {
  for ($k = 0; $k -lt $n -and -not $Exited; $k++) {
    Focus-Game
    [WbU]::keybd_event(0x12, 0, 0, [UIntPtr]::Zero); [WbU]::keybd_event(0x0D, 0, 0, [UIntPtr]::Zero)
    Start-Sleep -Milliseconds 60
    [WbU]::keybd_event(0x0D, 0, 2, [UIntPtr]::Zero); [WbU]::keybd_event(0x12, 0, 2, [UIntPtr]::Zero)
    Wait-Ms 3000
  }
  if ($Exited) { Note "altenter: the game EXITED at toggle $k" } else { Note "altenter: survived $n toggles" }
}
function Max-Restore([int]$n) {
  for ($k = 0; $k -lt $n -and -not $Exited; $k++) {
    # WM_SYSCOMMAND SC_MAXIMIZE / SC_RESTORE: what the caption buttons send.
    [WbU]::PostMessage($H, 0x0112, [IntPtr]0xF030, [IntPtr]::Zero) | Out-Null; Wait-Ms 2500
    [WbU]::PostMessage($H, 0x0112, [IntPtr]0xF120, [IntPtr]::Zero) | Out-Null; Wait-Ms 2500
  }
  if ($Exited) { Note "maxrestore: the game EXITED at cycle $k" } else { Note "maxrestore: survived $n cycles" }
}
function Esc-Keys([string]$t) { ($t.ToCharArray() | ForEach-Object { if ('+^%~(){}[]'.Contains([string]$_)) { '{' + $_ + '}' } else { [string]$_ } }) -join '' }

# --- the steps ---------------------------------------------------------------------------
$Aborted = ''
if ($J.build -ne '' -and $P -eq $null) { $Aborted = 'no game process' }
foreach ($st in $Steps) {
  if ($Aborted -ne '') { break }
  $Out.Add(('' + $Sw.ElapsedMilliseconds).PadLeft(7) + " [step $st]")
  $w = @($st -split ' ', 2); $cmd = $w[0]; $arg = if ($w.Count -gt 1) { $w[1] } else { '' }
  switch ($cmd) {
    'wait' {
      # wait <seconds> <regex>: until a log line since the start matches.
      $a2 = $arg -split ' ', 2; $limit = [int]$a2[0] * 1000; $rx = $a2[1]; $end = $Sw.ElapsedMilliseconds + $limit; $hit = $false
      $from = 0
      while ($Sw.ElapsedMilliseconds -lt $end -and -not $Exited -and $P -ne $null) {
        Pump
        for ($i = $from; $i -lt $Lines.Count; $i++) { if ($Lines[$i] -match $rx) { $hit = $true; break } }
        $from = $Lines.Count
        if ($hit) { break }
        Start-Sleep -Milliseconds 100
      }
      if (-not $hit) { Pump; for ($i = 0; $i -lt $Lines.Count; $i++) { if ($Lines[$i] -match $rx) { $hit = $true; break } } }
      if (-not $hit) { $Aborted = "wait timed out: $rx"; Note $Aborted } else { Note "matched: $rx" }
    }
    'sleep' { Wait-Ms ([int]([double]$arg * 1000)) }
    'mark' { Note "mark $arg" }
    'shot' { Save-Shot "$arg.png" $true }
    'desktop' { Save-Shot "$arg.png" $false }
    'mem' { Get-Mem $arg }
    'pm' { $a2 = $arg -split ' '; Run-PresentMon $a2[0] ([int]$a2[1]) }
    'drag' { Drag-Edges ([int]$arg) }
    'altenter' { Alt-Enter ([int]$arg) }
    'maxrestore' { Max-Restore ([int]$arg) }
    'focus' { Focus-Game }
    'keys' { Focus-Game; [System.Windows.Forms.SendKeys]::SendWait($arg); Wait-Ms 200 }
    'chat' {
      # Enter, the line, Enter. UNRELIABLE (MEASURED, round 890): the first chat of a run
      # usually lands; a later one often finds the chat line in another state, its Enter
      # closes the line and the letters land as hotkeys (H opened Help, U the guild window,
      # 1 and 2 pressed quick slots). Prefer env=OPENSRO_QA_COMMANDS=/a;/b (one batch per run).
      Focus-Game; [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); Wait-Ms 700
      [System.Windows.Forms.SendKeys]::SendWait((Esc-Keys $arg)); Wait-Ms 300; [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); Wait-Ms 500
    }
    'click' {
      $xy = $arg -split ' '; Focus-Game
      $pt = New-Object System.Drawing.Point 0, 0; [WbU]::ClientToScreen($H, [ref]$pt) | Out-Null
      [WbU]::SetCursorPos($pt.X + [int]$xy[0], $pt.Y + [int]$xy[1]) | Out-Null; Start-Sleep -Milliseconds 150
      [WbU]::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero); Start-Sleep -Milliseconds 60; [WbU]::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero); Wait-Ms 200
    }
    'dxdiag' {
      $f = Join-Path $RunDir 'dxdiag.txt'; Start-Process dxdiag -ArgumentList '/whql:off', '/t', $f -Wait -WindowStyle Hidden
      Note "dxdiag written: $(Test-Path $f)"
    }
    'quit' { if ($P -ne $null -and -not $Exited) { $Stopped = $true; Stop-Process -Id $P.Id -Force -ErrorAction SilentlyContinue; Wait-Ms 1500; Note 'stopped by the runner' } }
    default { Note "unknown step '$cmd'" }
  }
  if ($Exited -and $cmd -ne 'quit') { $Aborted = 'the game exited'; break }
}
# No steps: run until it exits, `stop_on` matched (3 s later), or `seconds` passed.
if ($Steps.Count -eq 0 -and $P -ne $null) {
  $end = [int]$J.seconds * 1000; $stopAt = -1
  while ($Sw.ElapsedMilliseconds -lt $end -and -not $Exited) {
    $n0 = $Lines.Count; Wait-Ms 150
    if ($J.stop_on -ne '' -and $stopAt -lt 0) { for ($i = $n0; $i -lt $Lines.Count; $i++) { if ($Lines[$i] -match $J.stop_on) { $stopAt = $Sw.ElapsedMilliseconds + 3000; break } } }
    if ($stopAt -ge 0 -and $Sw.ElapsedMilliseconds -ge $stopAt) { break }
  }
}

# --- the end -------------------------------------------------------------------------------
$code = ''
if ($P -ne $null) {
  Pump
  if (-not $Exited) { $Stopped = $true; Stop-Process -Id $P.Id -Force -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 1500; Note 'stopped by the runner at the end' }
  Start-Sleep -Milliseconds 500; Pump
  $code = if ($Stopped) { 'stopped' } else { $ExitCode }
}
New-Item -ItemType Directory -Force (Join-Path $RunDir 'dumps') | Out-Null
$dumps = @()
Start-Sleep -Seconds $(if ($Exited) { 5 } else { 0 })   # WER writes the dump after the process is gone
foreach ($d in $DumpDirs) {
  Get-ChildItem $d -Filter 'OpenSRO*.dmp' -ErrorAction SilentlyContinue | Where-Object { $_.LastWriteTime -ge $T0 } | ForEach-Object {
    Copy-Item $_.FullName (Join-Path $RunDir 'dumps'); $dumps += $_.Name }
}
if (Test-Path $LogPath) { Copy-Item $LogPath (Join-Path $RunDir 'game.log') -ErrorAction SilentlyContinue }
if ($SettingsBackup -ne $null) {
  if ($SettingsBackup -ne '') { Copy-Item $SettingsBackup $Settings -Force } else { Remove-Item $Settings -ErrorAction SilentlyContinue }
  Note 'settings: put back as they were before the run'
}
# A GPU hang the driver recovered from (TDR: "Display driver ... stopped responding and has
# successfully recovered", System log event 4101) leaves the game's device removed; Windows
# files a D3DDRED2 report (the DirectX 12 runtime's Device Removed Extended Data) beside it.
$tdr = @(Get-EventLog -LogName System -After $T0 -ErrorAction SilentlyContinue |
  Where-Object { $_.EventID -eq 4101 -or $_.Source -eq 'Display' })
foreach ($e in $tdr) { Note ("TDR {0:HH:mm:ss.fff} {1} id={2}: {3}" -f $e.TimeGenerated, $e.Source, $e.EventID, (($e.Message -split "`n")[0]).Trim()) }
$wer = @(Get-ChildItem 'C:\ProgramData\Microsoft\Windows\WER\ReportArchive', 'C:\ProgramData\Microsoft\Windows\WER\ReportQueue' -Directory -ErrorAction SilentlyContinue |
  Where-Object { $_.LastWriteTime -ge $T0 -and $_.Name -match 'VEN_|Kernel_141|Kernel_1a8|OpenSRO' })
if ($wer.Count -gt 0) {
  New-Item -ItemType Directory -Force (Join-Path $RunDir 'wer') | Out-Null
  foreach ($w in $wer) { Copy-Item -Recurse $w.FullName (Join-Path $RunDir 'wer') -ErrorAction SilentlyContinue; Note "WER report $($w.Name)" }
}
$Out | Set-Content -Encoding utf8 (Join-Path $RunDir 'timed.txt')
$crashed = $Exited -and -not $Stopped -and $code -ne '0x00000000'
@("name=$Name", "build=$($J.build)", "exit=$code", "crashed=$crashed", "aborted=$Aborted", "window_ms=$WinAt",
  "dumps=$($dumps -join ',')", "gpu_hangs_recovered=$($tdr.Count)", "elapsed_ms=$($Sw.ElapsedMilliseconds)") | Set-Content -Encoding utf8 (Join-Path $RunDir 'result.txt')
Set-Content -Path (Join-Path $RunDir 'done.txt') -Value 'done'
