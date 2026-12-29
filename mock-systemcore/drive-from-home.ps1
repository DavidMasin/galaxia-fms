<#
Lets someone drive the robot from home, and stops it again. For a computer beside the robot, on its network
(10.TE.AM.x). Start it with drive-from-home.cmd. See "Driving the robot from home" in README.md.

    .\drive-from-home.ps1                         a menu
    .\drive-from-home.ps1 -Do on -Minutes 60      without the menu: setup, on, off or status

It works through the ssh and scp that come with Windows, which may ask for the robot's password (systemcore).
#>
param(
    [ValidateSet("", "setup", "on", "off", "status")][string]$Do = "",
    [int]$Team = 0,
    [int]$Minutes = 120,
    [string]$User = "systemcore"
)

$ErrorActionPreference = "Stop"
$Remote = "/usr/local/sbin/galaxia-sc-remote"
$TailscaleFile = "tailscale_1.106.6_arm64.tgz"
$TailscaleHash = "76acc25127c51ea02241030e996e986144d8b9e1097140bba84bd37853ed0c28"

$teamFile = Join-Path $PSScriptRoot "drive-from-home.team.txt"
if ($Team -eq 0 -and (Test-Path $teamFile)) { $Team = [int](Get-Content $teamFile -TotalCount 1) }
if ($Team -eq 0) { $Team = [int](Read-Host "Team number") }
if ($Team -lt 1 -or $Team -gt 25599) { throw "A team number is between 1 and 25599." }
Set-Content -Path $teamFile -Value $Team
$robot = "10.{0}.{1}.2" -f [math]::Floor($Team / 100), ($Team % 100)

function Invoke-Robot([string]$Command) {
    # -t: sudo can ask for the password, and the sign-in link shows as soon as it is there.
    & ssh -t -o ConnectTimeout=6 "$User@$robot" $Command
    return
}

function Install-Remote {
    $download = Join-Path $PSScriptRoot $TailscaleFile
    if (-not (Test-Path $download) -or (Get-FileHash $download -Algorithm SHA256).Hash -ne $TailscaleHash) {
        Write-Host "Downloading Tailscale for the robot (37 MB)..."
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        $ProgressPreference = "SilentlyContinue"
        Invoke-WebRequest -UseBasicParsing "https://pkgs.tailscale.com/stable/$TailscaleFile" -OutFile $download
        if ((Get-FileHash $download -Algorithm SHA256).Hash -ne $TailscaleHash) {
            Remove-Item $download
            throw "The download is damaged (its checksum is wrong). Try again."
        }
    }
    Write-Host "Copying it to the robot at $robot..."
    & scp -o ConnectTimeout=6 $download (Join-Path $PSScriptRoot "sbin\galaxia-sc-remote") `
        (Join-Path $PSScriptRoot "systemd\galaxia-sc-remote.service") "${User}@${robot}:/tmp/"
    if ($LASTEXITCODE -ne 0) { throw "The robot at $robot could not be reached. Is it on, and the field in normal mode?" }
    Invoke-Robot ("sudo sh -c 'install -m 0755 /tmp/galaxia-sc-remote $Remote && " +
        "install -m 0644 /tmp/galaxia-sc-remote.service /etc/systemd/system/ && systemctl daemon-reload && " +
        "$Remote install /tmp/$TailscaleFile; rm -f /tmp/$TailscaleFile /tmp/galaxia-sc-remote /tmp/galaxia-sc-remote.service'")
    if ($LASTEXITCODE -ne 0) { throw "Setting the robot up failed: see the lines above." }
}

function Start-Remote {
    Write-Host ""
    Write-Host "Before you switch it on:" -ForegroundColor Yellow
    Write-Host "  - Stay beside the robot, with your hand near its main breaker. That is the stop that always works."
    Write-Host "  - Close the Driver Station on this computer: only one may be connected to the robot."
    Write-Host "  - Everyone is clear of the robot, and the person at home is on a call with you."
    if ((Read-Host "Type YES when that is so") -ne "YES") { Write-Host "Nothing was switched on."; return }
    Invoke-Robot "sudo $Remote on $Minutes"
    if ($LASTEXITCODE -ne 0) { Write-Warning "It is not on: see the lines above." }
}

function Stop-Remote {
    Invoke-Robot "sudo $Remote off"
    if ($LASTEXITCODE -ne 0) {
        Write-Host "THE ROBOT DID NOT CONFIRM. Switch it off at its main breaker." -ForegroundColor Red
    }
}

function Invoke-Choice([string]$Choice) {
    switch ($Choice) {
        "setup" { Install-Remote }
        "on" { Start-Remote }
        "off" { Stop-Remote }
        "status" { Invoke-Robot "$Remote status" }
    }
}

if ($Do -ne "") {
    Invoke-Choice $Do
    return
}
while ($true) {
    Write-Host ""
    Write-Host "Team $Team, robot at $robot"
    Write-Host "  1  Set the robot up (once)"
    Write-Host "  2  Let someone drive from home, for $Minutes minutes"
    Write-Host "  3  STOP: cut them off now"
    Write-Host "  4  Is it on, and who can reach the robot?"
    Write-Host "  5  Close"
    $choice = switch (Read-Host "Choose 1 to 5") { "1" { "setup" } "2" { "on" } "3" { "off" } "4" { "status" } "5" { "close" } default { "" } }
    if ($choice -eq "close") { return }
    try { Invoke-Choice $choice } catch { Write-Host $_.Exception.Message -ForegroundColor Red }
}
