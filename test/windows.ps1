# Runs the finished Windows programs. Usage: test\windows.ps1 DIST_FOLDER
$ErrorActionPreference = 'Stop'
$dist = (Resolve-Path $args[0]).Path
$report = Join-Path (Get-Location) 'windows-test.txt'
function Say($text) { Write-Host $text; Add-Content $report $text }
function Expect($what, $ok) { if ($ok) { Say "ok    $what" } else { Say "FAIL  $what"; exit 1 } }
Set-Content $report "Tested on $((Get-CimInstance Win32_OperatingSystem).Caption)"

# Command line
$w = & "$dist\geodice-cli.exe" encode '48.8583701, 2.2944813'
Expect "cli encode: $w" ($w -eq 'unrivaled spirits undercoat energetic flaccid playtime')
$w = 'my password' | & "$dist\geodice-cli.exe" encode --password '48.8583701, 2.2944813'
$d = 'my password' | & "$dist\geodice-cli.exe" decode --password $w 2>$null
Expect 'cli password round trip' ($d[0] -match '48\.8583688, 2\.2944812')

$null = '' | & "$dist\geodice-cli.exe" decode 2>$null
Expect 'cli without words stops when there is no keyboard' ($LASTEXITCODE -eq 2)

# Server, on a chosen port
$s = Start-Process "$dist\geodice-server.exe" -ArgumentList '--port', '9123' -PassThru -WindowStyle Hidden
Start-Sleep 3
$r = Invoke-WebRequest http://127.0.0.1:9123/ -UseBasicParsing
Expect 'server answers on --port 9123' ($r.StatusCode -eq 200 -and $r.Content -match 'geodice')
Stop-Process -Id $s.Id

# Desktop window
$out = Join-Path $env:TEMP 'geodice-selftest.txt'
$before = @(Get-ChildItem $env:TEMP -Directory -Filter 'geodice-*').Count
$p = Start-Process "$dist\geodice.exe" -ArgumentList '--self-test', $out -PassThru
$null = $p.Handle
for ($i = 0; $i -lt 90 -and -not (Test-Path $out); $i++) { Start-Sleep 1 }
Expect 'the window started' (Test-Path $out)
$all = Get-CimInstance Win32_Process
$ids = @($p.Id)
do { $n = $ids.Count; $ids = @($ids + ($all | Where-Object { $ids -contains $_.ParentProcessId }).ProcessId | Where-Object { $_ } | Select-Object -Unique) } while ($ids.Count -gt $n)
$tcp = @(Get-NetTCPConnection -ErrorAction SilentlyContinue | Where-Object { $ids -contains $_.OwningProcess })

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
[System.Drawing.Graphics]::FromImage($bmp).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$bmp.Save((Join-Path (Get-Location) 'windows-screenshot.png'))

Get-Content $out | ForEach-Object { Say "window: $_" }
Expect "the window's engine is running ($($ids.Count) processes)" ($ids.Count -gt 1)
$tcp | ForEach-Object { Say "tcp: $($_.State) $($_.LocalAddress):$($_.LocalPort) -> $($_.RemoteAddress):$($_.RemotePort)" }
Expect 'no open port' (@($tcp | Where-Object State -eq 'Listen').Count -eq 0)
Expect 'no connection to another computer' (@($tcp | Where-Object { $_.State -ne 'Listen' -and $_.State -ne 'Bound' -and $_.RemoteAddress -notin '127.0.0.1', '::1', '0.0.0.0', '::' }).Count -eq 0)
Expect 'the window closed' ($p.WaitForExit(60000))
Expect 'the self-test passed' ($p.ExitCode -eq 0)
$after = @(Get-ChildItem $env:TEMP -Directory -Filter 'geodice-*').Count
Get-ChildItem $env:TEMP -Recurse -Filter 'geodice-*' -Directory | Get-ChildItem -Recurse -File | Select-Object -First 10 | ForEach-Object { Say "left behind: $($_.FullName)" }
Expect 'the temporary profile was deleted' ($after -le $before)

exit 0 # not the exit status of the last program that was started
