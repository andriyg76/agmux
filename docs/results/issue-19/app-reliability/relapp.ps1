# relapp.ps1 -Side zmx|agmux: rel.ps1's steps against an agterm-win instance in Live mode whose AGTERM_ZMX_PATH is
# app-<side>\zmx.exe (zmx, or zmxshim before zmx and agmux); the restart is the app killed and started again.
# Writes relapp-<side>.json/.log. Stops only the instance it starts and the processes under app-<side>.
param([string]$Side, [int]$Seq = 60, [int]$Burst = 30, [int]$Load = 30, [int]$LoadSeconds = 60)
$ErrorActionPreference = 'Continue'
$root = 'C:\Users\andrij_hu\agmux19'
$pkg = "$root\app-$Side"
$app = 'C:\Users\andrij_hu\mac579\app'
$ctl = "$app\agtermctl.exe"
$env:AGTERM_STATE_DIR = "$root\appstate-$Side"
$log = "$root\relapp-$Side.log"
Remove-Item $log -ErrorAction SilentlyContinue
function Log($m) { "$(Get-Date -Format HH:mm:ss.fff) $m" | Tee-Object -Append $log | Out-Host }
$R = [ordered]@{ side = $Side }

function Ctl { & $ctl @args 2>&1 }
$script:appPid = 0
function Server-Pid { $script:appPid }
function Start-Server {
    $st = $env:AGTERM_STATE_DIR
    New-Item -ItemType Directory -Force "$st\windows" | Out-Null
    if (-not (Test-Path "$st\native.json")) {
        '{"general":{"restoreMode":"live","confirmCloseSession":false},"updates":{"launchedBefore":true}}' | Set-Content "$st\native.json"
    }
    $env:AGTERM_ZMX_PATH = "$pkg\zmx.exe"
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $script:appPid = (Start-Process "$app\agterm-win.exe" -PassThru).Id
    while ($sw.Elapsed.TotalSeconds -lt 60) {
        $t = Ctl tree --json
        if ("$t" -match '"ok":true') { return $sw.Elapsed.TotalMilliseconds }
        Start-Sleep -Milliseconds 250
    }
    throw "agterm-win $Side did not answer in 60 s"
}
function Stop-Server {
    $p = Server-Pid
    Stop-Process -Id $p -Force -ErrorAction SilentlyContinue
    Wait-Process -Id $p -Timeout 15 -ErrorAction SilentlyContinue
}
function New-Session { $o = "$(Ctl session new)".Trim(); if ($o -match '^[0-9A-F-]{36}$') { $o } else { Log "new failed: $o"; $null } }
# Types a marker and waits until its output (not the echoed line) shows; returns ms or -1.
function Probe($id, $tag, [int]$timeoutMs = 15000) {
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $r = if ($script:pwsh) { Ctl session type --target $id ('echo MK-$(1+1)-' + "$tag`r") } else { Ctl session type --target $id "echo MK-%USERNAME%-$tag`r" }
    if ("$r" -notmatch 'ok') { Log "type $id failed: $r"; return -1 }
    while ($sw.ElapsedMilliseconds -lt $timeoutMs) {
        $t = Ctl session text --target $id --lines 60
        $want = if ($script:pwsh) { '2' } else { $env:USERNAME }
        if ("$t" -match "MK-$want-$tag(\s|$)") { return $sw.ElapsedMilliseconds }
        Start-Sleep -Milliseconds 100
    }
    Log "probe $id $tag timed out: $((Ctl session text --target $id --lines 5) -join ' | ')"
    -1
}
function Close-Session($id) { $r = Ctl session close --target $id; if ("$r" -notmatch 'ok') { Log "close $id failed: $r"; $false } else { $true } }
function Pct($xs, $p) { if (-not $xs) { return $null }; $s = @($xs | Sort-Object); $s[[math]::Min($s.Count - 1, [math]::Floor($s.Count * $p))] }
# The processes under this side's daemons: the daemons are the session-host executables in the package directory.
function Host-Procs {
    $all = Get-CimInstance Win32_Process
    $daemons = @($all | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($pkg, 'OrdinalIgnoreCase') -and $_.CommandLine -match '\bdaemon\b|__daemon' })
    $ids = [Collections.Generic.HashSet[int]]::new(); $daemons | ForEach-Object { [void]$ids.Add([int]$_.ProcessId) }
    do { $n = $ids.Count; $all | Where-Object { $ids.Contains([int]$_.ParentProcessId) } | ForEach-Object { [void]$ids.Add([int]$_.ProcessId) } } while ($ids.Count -ne $n)
    $procs = @($all | Where-Object { $ids.Contains([int]$_.ProcessId) })
    $ws = ($procs | ForEach-Object { (Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue).WorkingSet64 } | Measure-Object -Sum).Sum
    $dws = ($daemons | ForEach-Object { (Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue).WorkingSet64 } | Measure-Object -Sum).Sum
    $th = ($daemons | ForEach-Object { (Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue).Threads.Count } | Measure-Object -Sum).Sum
    [ordered]@{ daemons = $daemons.Count; processes = $procs.Count
        byName = (($procs | Group-Object Name | Sort-Object Name | ForEach-Object { "$($_.Name) $($_.Count)" }) -join ', ')
        daemonThreads = $th; daemonWorkingSetMiB = [math]::Round($dws / 1MB, 1); allWorkingSetMiB = [math]::Round($ws / 1MB, 1) }
}
function Kill-Leftovers {
    Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($pkg, 'OrdinalIgnoreCase') } |
        ForEach-Object { taskkill /T /F /PID $_.ProcessId 2>&1 | Out-Null }
}

Kill-Leftovers
Remove-Item -Recurse -Force $env:AGTERM_STATE_DIR -ErrorAction SilentlyContinue
$R.serverStartMs = [math]::Round((Start-Server))
Start-Sleep 3
$base = Host-Procs  # the session the first window opens
$R.baseline = $base
Log "agterm-win $Side up pid $(Server-Pid) in $($R.serverStartMs) ms, baseline $($base.processes) processes"

# the shell agterm-win starts decides the marker's syntax: PowerShell's prompt starts with "PS "
$script:pwsh = $false
$id = New-Session
for ($i = 0; $i -lt 50; $i++) { $t = "$(Ctl session text --target $id --lines 10)"; if ($t -match 'PS [A-Z]:\\' -or $t -match '[A-Z]:\\[^>]*>') { break }; Start-Sleep -Milliseconds 200 }
$script:pwsh = $t -match 'PS [A-Z]:\\'
$R.shell = if ($script:pwsh) { 'powershell' } else { 'cmd' }
Log "shell: $($R.shell)"
[void](Close-Session $id)
Start-Sleep 2

# 1. seq: create, probe, close, one at a time
$lat = @(); $newMs = @(); $fail = 0
for ($i = 0; $i -lt $Seq; $i++) {
    $sw = [Diagnostics.Stopwatch]::StartNew(); $id = New-Session; $newMs += $sw.ElapsedMilliseconds
    if (-not $id) { $fail++; continue }
    $ms = Probe $id "s$i"
    if ($ms -lt 0) { $fail++ } else { $lat += $sw.ElapsedMilliseconds }
    if (-not (Close-Session $id)) { $fail++ }
}
Start-Sleep 10
$R.seq = [ordered]@{ cycles = $Seq; failed = $fail; newP50 = Pct $newMs 0.5; newMax = ($newMs | Measure-Object -Max).Maximum
    firstOutputP50 = Pct $lat 0.5; firstOutputP95 = Pct $lat 0.95; firstOutputMax = ($lat | Measure-Object -Max).Maximum
    leftAfterClose = (Host-Procs) }
Log "seq: $($R.seq | ConvertTo-Json -Compress)"

# 2. burst: parallel creates, then every one probed
$sw = [Diagnostics.Stopwatch]::StartNew()
$ids = @(1..$Burst | ForEach-Object -Parallel { "$(& $using:ctl session new 2>&1)".Trim() } -ThrottleLimit 16)
$burstMs = $sw.ElapsedMilliseconds
$good = @($ids | Where-Object { $_ -match '^[0-9A-F-]{36}$' })
$ids | Where-Object { $_ -notmatch '^[0-9A-F-]{36}$' } | ForEach-Object { Log "burst new failed: $_" }
$dead = 0; $i = 0
foreach ($id in $good) { if ((Probe $id "b$i") -lt 0) { $dead++ }; $i++ }
$R.burst = [ordered]@{ creates = $Burst; createFailed = $Burst - $good.Count; allCreatedMs = $burstMs; unresponsive = $dead; hosts = (Host-Procs) }
$closeFail = @($good | ForEach-Object -Parallel { "$(& $using:ctl session close --target $_ 2>&1)" } -ThrottleLimit 16 | Where-Object { $_ -notmatch 'ok' }).Count
Start-Sleep 10
$R.burst.closeFailed = $closeFail
$R.burst.leftAfterClose = (Host-Procs)
Log "burst: $($R.burst | ConvertTo-Json -Compress -Depth 4)"

# 3. load: every session prints a stream; text reads during it; then every session must still answer
$ids = @(); for ($i = 0; $i -lt $Load; $i++) { $id = New-Session; if ($id) { $ids += $id } }
$i = 0; foreach ($id in $ids) { [void](Probe $id "l$i"); $i++ }
$R.idle = Host-Procs
# a loop that ends by itself: cmd's `for /L` ignores Ctrl+C at the prompt
$loadLine = if ($script:pwsh) { '$e=(Get-Date).AddSeconds(' + $LoadSeconds + '); $i=0; while ((Get-Date) -lt $e) { $i++; "load line $i padding padding padding" }' + "`r" }
            else { 'powershell -NoProfile -Command "$e=(Get-Date).AddSeconds(' + $LoadSeconds + '); $i=0; while ((Get-Date) -lt $e) { $i++; ''load line '' + $i + '' padding padding padding'' }"' + "`r" }
foreach ($id in $ids) { [void](Ctl session type --target $id $loadLine) }
$reads = @(); $readFail = 0; $sw = [Diagnostics.Stopwatch]::StartNew(); $under = $null
while ($sw.Elapsed.TotalSeconds -lt $LoadSeconds) {
    foreach ($id in $ids) {
        $t0 = [Diagnostics.Stopwatch]::StartNew(); $t = Ctl session text --target $id --lines 5; $reads += $t0.ElapsedMilliseconds
        if ("$t" -notmatch 'load line') { $readFail++ }
    }
    if (-not $under -and $sw.Elapsed.TotalSeconds -gt $LoadSeconds / 2) { $under = Host-Procs }
}
Start-Sleep 5
$dead = 0; $i = 0
foreach ($id in $ids) { if ((Probe $id "a$i" 30000) -lt 0) { $dead++ }; $i++ }
$R.load = [ordered]@{ sessions = $ids.Count; seconds = $LoadSeconds; textReads = $reads.Count; textReadsWithoutOutput = $readFail
    textP50 = Pct $reads 0.5; textP95 = Pct $reads 0.95; textMax = ($reads | Measure-Object -Max).Maximum
    unresponsiveAfter = $dead; underLoad = $under }
Log "load: $($R.load | ConvertTo-Json -Compress -Depth 4)"

# 4. restart: the server goes away and comes back; its sessions must survive and answer
$before = Host-Procs
$sw = [Diagnostics.Stopwatch]::StartNew(); Stop-Server; $stopMs = $sw.ElapsedMilliseconds
Start-Sleep 3
$whileDown = Host-Procs
$upMs = Start-Server
$tree = Ctl tree --json | Out-String
$found = @($ids | Where-Object { $tree.Contains($_) }).Count
$dead = 0; $i = 0; $sw = [Diagnostics.Stopwatch]::StartNew()
foreach ($id in $ids) { if ((Probe $id "r$i" 30000) -lt 0) { $dead++ }; $i++ }
$R.restart = [ordered]@{ sessions = $ids.Count; daemonsBefore = $before.daemons; processesBefore = $before.processes
    daemonsWhileDown = $whileDown.daemons; processesWhileDown = $whileDown.processes; serverUpMs = [math]::Round($upMs)
    inTreeAfter = $found; unresponsiveAfter = $dead; allAnsweredMs = $sw.ElapsedMilliseconds; after = (Host-Procs) }
Log "restart: $($R.restart | ConvertTo-Json -Compress -Depth 4)"

# 5. cleanup: close everything; nothing of this side should stay
$sw = [Diagnostics.Stopwatch]::StartNew()
$closeFail = @($ids | ForEach-Object -Parallel { "$(& $using:ctl session close --target $_ 2>&1)" } -ThrottleLimit 16 | Where-Object { $_ -notmatch 'ok' }).Count
$closeMs = $sw.ElapsedMilliseconds
$goneMs = $null
while ($sw.Elapsed.TotalSeconds -lt 30) { if ((Host-Procs).processes -le $base.processes) { $goneMs = $sw.ElapsedMilliseconds; break }; Start-Sleep -Milliseconds 200 }
$R.cleanup = [ordered]@{ closeFailed = $closeFail; closeAllMs = $closeMs; allGoneMs = $goneMs; left = (Host-Procs) }
Log "cleanup: $($R.cleanup | ConvertTo-Json -Compress -Depth 4)"

Stop-Server
Kill-Leftovers
$R | ConvertTo-Json -Depth 5 | Set-Content "$root\relapp-$Side.json"
Log "done $Side"
