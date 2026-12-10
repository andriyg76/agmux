# Windows counterpart of scripts/bench.py: N sessions on zmx-win daemons vs N sessions on one agmux daemon, every
# session running benchgen.exe. zmx.exe lists and kills on both sides; agmux creates its own sessions (`agmux new`),
# zmx creates with `attach --detached`.
#   pwsh scripts/bench-windows.ps1 -Zmx zmx.exe -Agmux agmux.exe -Gen benchgen.exe -N 100 -Out results
# Spawned processes come from WMI's Win32_ProcessStartTrace, which needs an elevated shell (CI runners are).
param(
    [Parameter(Mandatory)] [string]$Zmx,
    [Parameter(Mandatory)] [string]$Agmux,
    [Parameter(Mandatory)] [string]$Gen,
    [int]$N = 100,
    [int]$IdleSeconds = 10,
    [int]$LoadSeconds = 15,
    [Parameter(Mandatory)] [string]$Out
)
$ErrorActionPreference = 'Stop'
$Zmx = (Resolve-Path $Zmx).Path
$Agmux = (Resolve-Path $Agmux).Path
$Gen = (Resolve-Path $Gen).Path
New-Item -ItemType Directory -Force $Out | Out-Null
$Watched = 'zmx', 'agmux', 'conhost', 'OpenConsole', 'benchgen'

function UnixNs { ([DateTime]::UtcNow.Ticks - 621355968000000000) * 100 }

function Invoke-Exe([string]$Exe, [string[]]$Arguments, [string]$Dir) {
    $psi = [Diagnostics.ProcessStartInfo]::new($Exe)
    foreach ($a in $Arguments) { $psi.ArgumentList.Add($a) }
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.RedirectStandardInput = $true
    foreach ($k in @($psi.Environment.Keys)) { if ($k -like 'ZMX_*') { $psi.Environment.Remove($k) | Out-Null } }
    $psi.Environment['ZMX_DIR'] = $Dir
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $p = [Diagnostics.Process]::Start($psi)
    $p.StandardInput.Close()
    $o = $p.StandardOutput.ReadToEndAsync()
    $e = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit(120000)) { $p.Kill($true); throw "$Exe $Arguments did not exit" }
    $ms = $sw.Elapsed.TotalMilliseconds
    [void][Threading.Tasks.Task]::WaitAll(@($o, $e), 5000)
    [pscustomobject]@{ Code = $p.ExitCode; Ms = $ms; Out = $o.Result + $e.Result }
}

# The side's own processes: every watched one started since the side began, the runner's are older.
function Get-SideProcs([datetime]$Since) {
    @(Get-Process -Name $Watched -ErrorAction SilentlyContinue | Where-Object { try { $_.StartTime -ge $Since } catch { $false } })
}

function Measure-Procs([datetime]$Since) {
    $procs = Get-SideProcs $Since
    $byName = [ordered]@{}
    foreach ($g in $procs | Group-Object ProcessName) {
        $byName[$g.Name] = [ordered]@{
            count     = $g.Count
            threads   = ($g.Group | ForEach-Object { $_.Threads.Count } | Measure-Object -Sum).Sum
            ws_mib    = [math]::Round(($g.Group | Measure-Object WorkingSet64 -Sum).Sum / 1MB, 1)
            priv_mib  = [math]::Round(($g.Group | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB, 1)
        }
    }
    $cpu = @{}
    foreach ($p in $procs) { $cpu[$p.Id] = [ordered]@{ name = $p.ProcessName; s = $p.TotalProcessorTime.TotalSeconds } }
    [ordered]@{ total = $procs.Count; by_name = $byName; cpu = $cpu }
}

# CPU over a window, % of one core, per process name; a process must live through the whole window to count.
function Measure-Cpu($Before, $After, [double]$Seconds) {
    $sum = [ordered]@{}
    foreach ($id in $After.cpu.Keys) {
        if (-not $Before.cpu.ContainsKey($id)) { continue }
        $n = $After.cpu[$id].name
        $sum[$n] = [double]$sum[$n] + $After.cpu[$id].s - $Before.cpu[$id].s
    }
    $r = [ordered]@{}
    foreach ($k in $sum.Keys) { $r[$k] = [math]::Round(100 * $sum[$k] / $Seconds, 1) }
    $r
}

function Pct([double[]]$v, [double]$q) {
    if (-not $v.Count) { return $null }
    $s = $v | Sort-Object
    [math]::Round($s[[math]::Min($s.Count - 1, [int][math]::Floor($q * $s.Count))], 1)
}

function Wait-Settled {
    # one-minute load average has no Windows counterpart; the processor queue settles in seconds instead
    for ($i = 0; $i -lt 30; $i++) {
        $q = (Get-CimInstance Win32_PerfFormattedData_PerfOS_System).ProcessorQueueLength
        $c = (Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'").PercentProcessorTime
        if ($q -lt 2 -and $c -lt 20) { return }
        Start-Sleep 1
    }
}

function Measure-List([string]$Dir) {
    $ms = @(1..3 | ForEach-Object { (Invoke-Exe $Zmx @('list') $Dir).Ms })
    Pct $ms 0.5
}

function Invoke-Side([string]$Side) {
    Wait-Settled
    $dir = Join-Path $env:RUNNER_TEMP "zb-$Side-$N"
    if (-not $env:RUNNER_TEMP) { $dir = Join-Path ([IO.Path]::GetTempPath()) "zb-$Side-$N" }
    Remove-Item -Recurse -Force $dir -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force (Join-Path $dir 'starts') | Out-Null
    $flag = Join-Path $dir 'load'
    $since = (Get-Date).AddSeconds(-1)
    $before = (Get-Process).Count

    Get-Event -SourceIdentifier pstart -ErrorAction SilentlyContinue | Remove-Event
    $traceFrom = [DateTime]::UtcNow
    $create = @(); $exec = @()
    for ($i = 0; $i -lt $N; $i++) {
        $name = "b$i"
        $start = Join-Path $dir "starts\$name"
        $t0 = UnixNs
        $r = if ($Side -eq 'zmx') {
            Invoke-Exe $Zmx @('attach', '--detached', $name, $Gen, $start, $flag) $dir
        } else {
            Invoke-Exe $Agmux @('new', $name, $Gen, $start, $flag) $dir
        }
        if ($r.Code -ne 0) { throw "$Side create $name exited $($r.Code): $($r.Out)" }
        $create += $r.Ms
        $deadline = [DateTime]::UtcNow.AddSeconds(10)
        while (-not (Test-Path $start) -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 5 }
        $ns = [long](Get-Content $start -Raw -ErrorAction SilentlyContinue)
        if ($ns) { $exec += ($ns - $t0) / 1e6 }
    }
    $createSeconds = ([DateTime]::UtcNow - $traceFrom).TotalSeconds
    Start-Sleep 3 # WMI delivers start traces late
    $spawned = [ordered]@{}
    foreach ($ev in @(Get-Event -SourceIdentifier pstart -ErrorAction SilentlyContinue)) {
        $nm = [IO.Path]::GetFileNameWithoutExtension($ev.SourceEventArgs.NewEvent.ProcessName)
        $spawned[$nm] = [int]$spawned[$nm] + 1
    }
    Get-Event -SourceIdentifier pstart -ErrorAction SilentlyContinue | Remove-Event

    Start-Sleep $IdleSeconds
    $idleA = Measure-Procs $since
    Start-Sleep $IdleSeconds
    $idleB = Measure-Procs $since
    $listIdle = Measure-List $dir

    New-Item -ItemType File $flag | Out-Null
    Start-Sleep 2
    $loadA = Measure-Procs $since
    Start-Sleep $LoadSeconds
    $loadB = Measure-Procs $since
    $listLoad = Measure-List $dir
    $screen = @(1..3 | ForEach-Object { (Invoke-Exe $Zmx @('history', 'b0') $dir).Ms })

    $names = @(0..($N - 1) | ForEach-Object { "b$_" })
    $kill = Invoke-Exe $Zmx (@('kill') + $names) $dir
    $sw = [Diagnostics.Stopwatch]::StartNew()
    while ((Get-SideProcs $since).Count -and $sw.Elapsed.TotalSeconds -lt 60) { Start-Sleep -Milliseconds 100 }
    $left = (Get-SideProcs $since).Count
    Get-SideProcs $since | Stop-Process -Force -ErrorAction SilentlyContinue

    [ordered]@{
        side             = $Side
        host_procs_before = $before
        create_ms        = [ordered]@{ p50 = Pct $create 0.5; p90 = Pct $create 0.9; max = Pct $create 1; first = [math]::Round($create[0], 1) }
        exec_ms          = [ordered]@{ p50 = Pct $exec 0.5; p90 = Pct $exec 0.9; n = $exec.Count }
        create_seconds   = [math]::Round($createSeconds, 2)
        spawned          = $spawned
        idle             = [ordered]@{ procs = $idleB.by_name; total = $idleB.total; cpu = Measure-Cpu $idleA $idleB $IdleSeconds }
        load             = [ordered]@{ procs = $loadB.by_name; total = $loadB.total; cpu = Measure-Cpu $loadA $loadB $LoadSeconds }
        list_ms          = [ordered]@{ idle = $listIdle; load = $listLoad }
        history_ms_load  = Pct $screen 0.5
        kill             = [ordered]@{ code = $kill.Code; ms = [math]::Round($kill.Ms, 1); gone_ms = [math]::Round($sw.Elapsed.TotalMilliseconds, 1); left = $left }
    }
}

Register-CimIndicationEvent -ClassName Win32_ProcessStartTrace -SourceIdentifier pstart | Out-Null
try {
    $res = [ordered]@{
        n     = $N
        os    = (Get-CimInstance Win32_OperatingSystem).Caption + ' ' + [Environment]::OSVersion.Version
        cpu   = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name + " x$([Environment]::ProcessorCount)"
        ram_gib = [math]::Round((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB, 1)
        zmx   = ((Invoke-Exe $Zmx @('version') $env:TEMP).Out.Trim() -split "`r?`n")[0]
        agmux = (Invoke-Exe $Agmux @('version') $env:TEMP).Out.Trim()
        sides = @((Invoke-Side zmx), (Invoke-Side agmux))
    }
} finally {
    Unregister-Event -SourceIdentifier pstart -ErrorAction SilentlyContinue
}
$res | ConvertTo-Json -Depth 8 | Set-Content (Join-Path $Out "bench-$N.json")

function Row([string]$Label, [scriptblock]$F) { "| $Label | $(& $F $res.sides[0]) | $(& $F $res.sides[1]) |" }
function Names($h) { ($h.Keys | ForEach-Object { "$_ $($h[$_].count)" }) -join ', ' }
function Sum($h, $f) { [math]::Round((@($h.Values | ForEach-Object { $_[$f] }) | Measure-Object -Sum).Sum, 1) }
function CpuS($h) { ($h.Keys | ForEach-Object { "$_ $($h[$_])%" }) -join ', ' }
$md = @(
    "# Windows bench, N=$N"
    ''
    "$($res.os); $($res.cpu); $($res.ram_gib) GiB. zmx: ``$($res.zmx)``; agmux: ``$($res.agmux)``."
    ''
    '| metric | zmx | agmux |'
    '|---|---|---|'
    (Row 'host processes before' { param($s) $s.host_procs_before })
    (Row 'side processes, idle' { param($s) "$($s.idle.total) ($(Names $s.idle.procs))" })
    (Row 'threads, idle' { param($s) Sum $s.idle.procs 'threads' })
    (Row 'processes spawned while creating' { param($s) "$(($s.spawned.Values | Measure-Object -Sum).Sum) ($(($s.spawned.Keys | ForEach-Object { "$_ $($s.spawned[$_])" }) -join ', '))" })
    (Row 'working set idle / load, MiB' { param($s) "$(Sum $s.idle.procs 'ws_mib') / $(Sum $s.load.procs 'ws_mib')" })
    (Row 'private bytes idle / load, MiB' { param($s) "$(Sum $s.idle.procs 'priv_mib') / $(Sum $s.load.procs 'priv_mib')" })
    (Row 'CPU idle, % of a core' { param($s) CpuS $s.idle.cpu })
    (Row 'CPU under load, % of a core' { param($s) CpuS $s.load.cpu })
    (Row 'create p50 / p90 / first, ms' { param($s) "$($s.create_ms.p50) / $($s.create_ms.p90) / $($s.create_ms.first)" })
    (Row 'program start p50 / p90, ms' { param($s) "$($s.exec_ms.p50) / $($s.exec_ms.p90)" })
    (Row "all $N creates, s" { param($s) $s.create_seconds })
    (Row 'zmx list idle / load, ms' { param($s) "$($s.list_ms.idle) / $($s.list_ms.load)" })
    (Row 'zmx history under load, ms' { param($s) $s.history_ms_load })
    (Row 'kill all: command / processes gone, ms' { param($s) "$($s.kill.ms) / $($s.kill.gone_ms) (left $($s.kill.left))" })
)
$md -join "`n" | Set-Content (Join-Path $Out "bench-$N.md")
$md -join "`n"
