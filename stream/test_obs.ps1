# Runs a version of OBS with simulated cameras and tries everything with it that the livestream needs, without going
# live. It puts OBS among the installed programs, so it is only for a computer that is thrown away afterwards, as the one
# of the automatic tests:
#   test_obs.ps1 -Programs <folder with galaxia-camera.exe, ffmpeg.exe and galaxia-stream.exe> -Version 33.0.3
#       -Results <folder for pictures and logs>
# With -Trial it also streams to this same computer, and measures what recordings, uploads and smaller films cost the
# stream: tools/load-trial, whose program is then in the same folder.
param([string]$Programs, [string]$Version, [string]$Results, [switch]$Trial)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # Drawing it takes longer than the download.
if ($env:CI -ne 'true') { throw 'Not here: this replaces the OBS of this computer and its settings.' }
$page = 'http://localhost:8792'
$obs = "$env:ProgramFiles\obs-studio"
$settings = "$env:APPDATA\obs-studio"
New-Item -ItemType Directory -Force $Results | Out-Null

function State { Invoke-RestMethod "$page/state.json" -TimeoutSec 5 }
function Within([int]$seconds, [string]$what, [scriptblock]$holds) {
    $end = (Get-Date).AddSeconds($seconds)
    while ($true) {
        $good = try { & $holds } catch { $false } # Nothing answers yet.
        if ($good) { break }
        if ((Get-Date) -gt $end) {
            try { State | ConvertTo-Json -Depth 6 | Write-Host } catch { Write-Host "The page does not answer: $_" }
            throw "not within $seconds s: $what"
        }
        Start-Sleep -Milliseconds 250
    }
    Write-Host "ok: $what"
}
function Order([hashtable]$order) {
    $answer = Invoke-WebRequest "$page/command" -Method Post -ContentType 'application/json' -TimeoutSec 60 `
        -Body ($order | ConvertTo-Json) -SkipHttpErrorCheck
    if ($answer.StatusCode -ne 200) { throw "'$($order.command)' was refused: $($answer.Content)" }
    Write-Host "ok: $($order.command) $($order.layout)"
}
function Start-Program([string]$name, [string[]]$options) {
    $more = if ($options) { @{ ArgumentList = $options } } else { @{} }
    # An input that is a pipe would mean that the camera program started it.
    Set-Content "$Results\$name-input.txt" '' -NoNewline
    Start-Process "$Programs\$name.exe" @more -PassThru -NoNewWindow -RedirectStandardInput "$Results\$name-input.txt" `
        -RedirectStandardOutput "$Results\$name-output.txt" -RedirectStandardError "$Results\$name.txt"
}

# The test of the internet sends 100 MB to a public server. It says nothing about OBS, so here it finds no server.
$hosts = "$env:SystemRoot\System32\drivers\etc\hosts"
if (-not (Select-String -Quiet -SimpleMatch 'speed.cloudflare.com' $hosts)) {
    Add-Content $hosts "`r`n127.0.0.1 speed.cloudflare.com"
}

$release = Invoke-RestMethod "https://api.github.com/repos/obsproject/obs-studio/releases/tags/$Version" `
    -Headers @{ Authorization = "Bearer $env:GH_TOKEN" }
$file = @($release.assets | Where-Object name -Match '^OBS-Studio-.*Windows(-x64)?\.zip$')
if ($file.Count -ne 1) { throw "OBS $Version has no download that this test knows: $($release.assets.name)" }
Invoke-WebRequest $file[0].browser_download_url -OutFile "$env:RUNNER_TEMP\obs.zip"
$sum = 'sha256:' + (Get-FileHash "$env:RUNNER_TEMP\obs.zip").Hash
if ($file[0].digest -and $file[0].digest -ne $sum) { throw "the download of OBS $Version is damaged" }
foreach ($old in $obs, $settings, "$env:APPDATA\Galaxia stream") {
    if (Test-Path $old) { Remove-Item -Recurse -Force $old }
}
Expand-Archive "$env:RUNNER_TEMP\obs.zip" $obs
# As after its first start by a person, who closes the assistant and does not take an update.
New-Item -ItemType Directory $settings | Out-Null
foreach ($name in 'global.ini', 'user.ini') { # Older versions keep it in the first.
    Set-Content "$settings\$name" "[General]`r`nFirstRun=true`r`nEnableAutoUpdates=false"
}

# This computer has few processors and no graphics card, so OBS draws with the processors and could leave the cameras
# none. So their pictures are small, made beforehand, and OBS comes after them.
$videos = 1..3 | ForEach-Object {
    $video = "$Programs\camera-$_.mp4"
    & "$Programs\ffmpeg.exe" -y -loglevel error -f lavfi -i "testsrc2=size=640x360:rate=30,hue=h=$($_ * 75)" -t 20 `
        -c:v libx264 -preset ultrafast -pix_fmt yuv420p $video
    if ($LASTEXITCODE) { throw 'ffmpeg makes no video.' }
    $video
}

$started = @()
try {
    $started += Start-Program 'galaxia-camera' 'demo', '-videos', ($videos -join ',')
    $started += Start-Program 'galaxia-stream'
    Within 60 'three simulated cameras are live' { @((State).cameras | Where-Object live).Count -eq 3 }
    Order @{ command = 'open-obs' }
    # Its version comes a moment after the connection.
    Within 90 'OBS is open and connected' { $now = (State).obs; $now.connected -and $now.version }
    $again = Invoke-WebRequest "$page/command" -Method Post -ContentType 'application/json' -TimeoutSec 60 `
        -Body '{"command": "open-obs"}' -SkipHttpErrorCheck
    if ($again.StatusCode -eq 200) { throw 'The program did not see that OBS runs, and opened it twice.' }
    # Its browser's processes, which come later, take this over.
    Get-Process obs64 | ForEach-Object { $_.PriorityClass = 'BelowNormal' }
    $running = (State).obs.version
    if ($running -ne $Version) { throw "OBS says that it is $running and not $Version" }
    Order @{ command = 'set-up' }
    Within 15 'the scenes are in OBS' { (State).ready }

    Start-Sleep 10 # Its pages load, and the cameras are steady again.
    Within 30 'three cameras are live beside OBS' { @((State).cameras | Where-Object live).Count -eq 3 }
    Order @{ command = 'test-everything' }
    Within 180 'the test has ended' { -not (State).test.running }
    $found = @((State).test.results)
    $found | ForEach-Object { Write-Host "    $($_.state): $($_.text)" }
    # Without a graphics card OBS misses pictures of the usual size whatever else runs. That says something about this
    # computer and nothing about OBS. The trial below measures it with pictures that such a computer can draw.
    $slow = 'A stream and the recordings at once are too much for this computer: OBS missed *'
    $bad = @($found | Where-Object { $_.state -eq 'bad' -and $_.text -notlike 'The internet: *' -and $_.text -notlike $slow })
    if ($bad) { throw "Check everything found: $($bad.text -join ' ')" }
    # A step that was left out must not look like one that went well.
    foreach ($text in 'OBS shows 3 of 3 cameras, and they move.', 'The overlay is open in OBS.',
        'A replay was played.', 'A recording was made, and removed again.') {
        if ($found.text -notcontains $text) { throw "Check everything did not say: $text" }
    }
    if (-not ($found.text -match '^(A stream and the recordings at once |This computer can stream and record at once)')) {
        throw 'Check everything did not say whether this computer can stream and record at once.'
    }

    foreach ($layout in 'full', 'insets', 'all', 'title') {
        Order @{ command = 'layout'; layout = $layout; camera = 'demo-2' }
        Within 5 "$layout is on air" { (State).layout -eq $layout }
        Start-Sleep 1
        Invoke-WebRequest "$page/preview.jpg" -OutFile "$Results\$layout.jpg"
    }
    $state = State
    if ($state.obs.streaming -or $state.service.key_set) { throw 'OBS streams or has a stream key. This test gives it none.' }
    Write-Host "All is well with OBS $Version."

    if ($Trial) {
        & "$Programs\load-trial.exe" -small -line 8 -step 30s -ffmpeg "$Programs\ffmpeg.exe" -report "$Results\trial.md"
        $good = $LASTEXITCODE -eq 0
        if ($env:GITHUB_STEP_SUMMARY) { Get-Content "$Results\trial.md" >> $env:GITHUB_STEP_SUMMARY }
        if (-not $good) { throw 'The livestream lost something to what else runs on the computer.' }
    }
} finally {
    Get-Process obs64, obs-browser-page -ErrorAction SilentlyContinue | Stop-Process -Force
    $started | Stop-Process -Force -ErrorAction SilentlyContinue
    Get-Process ffmpeg -ErrorAction SilentlyContinue | Where-Object Path -Like "$Programs\*" | Stop-Process -Force
    Copy-Item "$settings\logs" "$Results\obs-logs" -Recurse -ErrorAction SilentlyContinue
    Start-Sleep 2 # Windows holds their files for a moment longer.
}
