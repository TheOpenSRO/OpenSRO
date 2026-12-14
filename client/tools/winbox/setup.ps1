# winbox setup (round 890, OURS): prepares a Windows test machine for winbox.sh. Run over SSH
# as the machine's signed-in desktop user (an administrator). Idempotent.
#   <root>\builds  installs (one folder each; their pk2 folder a junction to <root>\pk2)
#   <root>\pk2     the retail archives, copied once
#   <root>\runs    one folder per run (runner.ps1)
#   <root>\dumps   crash dumps (Windows Error Reporting's LocalDumps for OpenSRO.exe)
#   <root>\tools   runner.ps1, launch.ps1, PresentMon.exe
#   <root>\jobs    the job being run
param([string]$Root = 'C:\OpenSRO-test')
$ProgressPreference = 'SilentlyContinue'; $ErrorActionPreference = 'Stop'
foreach ($d in 'builds', 'pk2', 'runs', 'dumps', 'tools', 'jobs', 'zips') { New-Item -ItemType Directory -Force (Join-Path $Root $d) | Out-Null }
# Crash dumps: WER's per-application LocalDumps (a minidump: every thread's stack and the
# module list), and no "has stopped working" dialog waiting on the desktop.
$ld = 'HKLM:\SOFTWARE\Microsoft\Windows\Windows Error Reporting\LocalDumps\OpenSRO.exe'
New-Item -Force $ld | Out-Null
New-ItemProperty -Force $ld -Name DumpFolder -PropertyType ExpandString -Value (Join-Path $Root 'dumps') | Out-Null
New-ItemProperty -Force $ld -Name DumpCount -PropertyType DWord -Value 50 | Out-Null
New-ItemProperty -Force $ld -Name DumpType -PropertyType DWord -Value 1 | Out-Null
New-ItemProperty -Force 'HKLM:\SOFTWARE\Microsoft\Windows\Windows Error Reporting' -Name DontShowUI -PropertyType DWord -Value 1 | Out-Null
# The two tasks: the runner elevated (PresentMon's ETW session), the game not.
# The local account by its machine's name: over SSH USERDOMAIN reads WORKGROUP.
$user = "$env:COMPUTERNAME\$env:USERNAME"
$set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Hours 3) -MultipleInstances IgnoreNew
$ps = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
$a1 = New-ScheduledTaskAction -Execute $ps -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$Root\tools\runner.ps1`""
$a2 = New-ScheduledTaskAction -Execute $ps -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$Root\tools\launch.ps1`""
Register-ScheduledTask -Force -TaskName 'OpenSROTest-Runner' -Action $a1 -Settings $set `
  -Principal (New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Highest) | Out-Null
Register-ScheduledTask -Force -TaskName 'OpenSROTest-Game' -Action $a2 -Settings $set `
  -Principal (New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited) | Out-Null
$x = Get-Process explorer -IncludeUserName -ErrorAction SilentlyContinue | Select-Object -First 1
$tasks = @(Get-ScheduledTask -TaskName 'OpenSROTest-*' -ErrorAction SilentlyContinue).Count
"$env:COMPUTERNAME setup: root $Root, $tasks of 2 tasks registered for $user, desktop session of $($x.UserName), LocalDumps -> $Root\dumps"
