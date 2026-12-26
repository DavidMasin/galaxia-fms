# Starts the camera program as a person does, ends it by force, puts it on again and ends it. It changes what starts with
# Windows, so it is only for a computer that is thrown away afterwards, as the one of the automatic tests:
#   test_start.ps1 <the folder with galaxia-camera.exe, ffmpeg.exe and galaxia-stream.exe>
param([string]$folder)
$ErrorActionPreference = 'Stop'
if ($env:CI -ne 'true') { throw 'Not here: this changes what starts with Windows.' }
$installed = Join-Path $env:LOCALAPPDATA 'Galaxia cameras\program'
$page = 'http://localhost:8793'

function Within([int]$seconds, [string]$what, [scriptblock]$holds) {
    $end = (Get-Date).AddSeconds($seconds)
    while (-not (& $holds)) {
        if ((Get-Date) -gt $end) {
            Get-Content (Join-Path $env:LOCALAPPDATA 'Galaxia cameras\log.txt') -ErrorAction SilentlyContinue
            Get-Process galaxia* | Format-Table Id, Path
            throw "FAILED: $what"
        }
        Start-Sleep -Milliseconds 250
    }
    Write-Output "ok: $what"
}
function Answers { try { (Invoke-RestMethod "$page/state.json" -TimeoutSec 3).galaxia_camera } catch { $false } }
function Cameras { @(Get-Process galaxia-camera -ErrorAction SilentlyContinue).Count }
function Streams { @(Get-Process galaxia-stream -ErrorAction SilentlyContinue).Count }
# The one that shows the page. The other galaxia-camera is its keeper.
function Worker { (Get-NetTCPConnection -LocalPort 8793 -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1).OwningProcess }
function Start-It([string]$program) {
    & $program start -hidden
    if ($LASTEXITCODE -ne 0) { throw "FAILED: start gave $LASTEXITCODE" }
}

Start-It "$folder\galaxia-camera.exe"
Within 5 'its page answers' { Answers }
Within 10 'the livestream program runs beside it, once' { (Streams) -eq 1 }
$run = (Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run').'Galaxia cameras'
if ($run -ne "`"$installed\galaxia-camera.exe`" start -hidden") { throw "FAILED: it starts with Windows, but as: $run" }
Write-Output 'ok: it starts with Windows'

$before = Worker
Stop-Process -Id $before -Force
Within 20 'it comes back after it was ended by force' { (Answers) -and (Worker) -ne $before }
# One that ended is still listed for a moment.
$before = (Get-Process galaxia-stream).Id
Stop-Process -Id $before -Force
Within 25 'so does the livestream program' {
    @(Get-Process galaxia-stream -ErrorAction SilentlyContinue | Where-Object Id -ne $before).Count -eq 1
}

# As at the next sign-in, while it runs already.
Start-It "$installed\galaxia-camera.exe"
Start-Sleep 2
if ((Cameras) -ne 2 -or (Streams) -ne 1) { throw "FAILED: $(Cameras) camera and $(Streams) livestream programs run" }
Write-Output 'ok: a second start changes nothing'

# A newer version, while the old one runs.
Add-Content "$folder\galaxia-camera.exe" 'newer'
Add-Content "$folder\galaxia-stream.exe" 'newer'
Start-It "$folder\galaxia-camera.exe"
Within 5 'the newer one answers' { Answers }
Within 10 'with one livestream program' { (Streams) -eq 1 }
foreach ($name in 'galaxia-camera.exe', 'galaxia-stream.exe') {
    if ((Get-FileHash "$folder\$name").Hash -ne (Get-FileHash "$installed\$name").Hash) { throw "FAILED: $name is still the old one" }
}
Write-Output 'ok: both files are the newer ones'

$keeper = Get-Process galaxia-camera | Where-Object Id -ne (Worker)
Stop-Process -Id $keeper.Id -Force
Within 10 'nothing is left when the keeper is ended by force' { (Cameras) -eq 0 -and (Streams) -eq 0 }
Invoke-Expression $run.Insert(0, '& ')
Within 10 'it starts as at a sign-in' { (Answers) -and (Streams) -eq 1 }

Invoke-RestMethod "$page/do" -Method Post -ContentType 'application/json' -Body '{"autostart": false}' | Out-Null
if ((Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run').'Galaxia cameras') { throw 'FAILED: it still starts with Windows' }
Invoke-RestMethod "$page/do" -Method Post -ContentType 'application/json' -Body '{"quit": true}' | Out-Null
Within 15 'everything ends from its page' { (Cameras) -eq 0 -and (Streams) -eq 0 }
Write-Output 'All is well.'
