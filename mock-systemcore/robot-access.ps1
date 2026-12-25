<#
Chooses which devices can reach the robot, from a computer on its network (10.TE.AM.x). Start it with
robot-access.cmd. See "Who can reach the robot" in README.md.

It works through the ssh and scp that come with Windows, which may ask for the robot's password (systemcore).
#>
param([int]$Team = 0, [string]$User = "systemcore")

$ErrorActionPreference = "Stop"
$Access = "/usr/local/sbin/galaxia-sc-access"

# The same file drive-from-home.ps1 keeps the number in.
$teamFile = Join-Path $PSScriptRoot "drive-from-home.team.txt"
if ($Team -eq 0 -and (Test-Path $teamFile)) { $Team = [int](Get-Content $teamFile -TotalCount 1) }
if ($Team -eq 0) { $Team = [int](Read-Host "Team number") }
if ($Team -lt 1 -or $Team -gt 25599) { throw "A team number is between 1 and 25599." }
Set-Content -Path $teamFile -Value $Team
$robot = "10.{0}.{1}.2" -f [math]::Floor($Team / 100), ($Team % 100)

function Invoke-Robot([string]$Command) { & ssh -t -o ConnectTimeout=6 "$User@$robot" $Command }

# What is typed here ends up in a command on the robot, so only plain names and addresses pass.
function Read-Word([string]$Question) {
    $word = (Read-Host $Question).Trim()
    if ($word -notmatch '^[A-Za-z0-9][A-Za-z0-9.:_-]*$') { throw "Use letters, digits, dots and dashes, without spaces." }
    return $word
}

function Install-Access {
    & scp -o ConnectTimeout=6 (Join-Path $PSScriptRoot "sbin\galaxia-sc-access") `
        (Join-Path $PSScriptRoot "systemd\galaxia-sc-access.service") "${User}@${robot}:/tmp/"
    if ($LASTEXITCODE -ne 0) { throw "The robot at $robot could not be reached. Is it on, and the field in normal mode?" }
    Invoke-Robot ("sudo sh -c 'install -m 0755 /tmp/galaxia-sc-access $Access && " +
        "install -m 0644 /tmp/galaxia-sc-access.service /etc/systemd/system/ && systemctl daemon-reload && " +
        "systemctl enable galaxia-sc-access; rm -f /tmp/galaxia-sc-access /tmp/galaxia-sc-access.service' && $Access")
    if ($LASTEXITCODE -ne 0) { throw "Setting the robot up failed: see the lines above." }
}

while ($true) {
    Write-Host ""
    Write-Host "Team $Team, robot at $robot"
    Write-Host "  1  Show who can reach the robot"
    Write-Host "  2  Add a device"
    Write-Host "  3  Remove a device"
    Write-Host "  4  Switch the list ON: only these devices"
    Write-Host "  5  Switch the list OFF: every device"
    Write-Host "  6  Set the robot up (once)"
    Write-Host "  7  Close"
    try {
        switch (Read-Host "Choose 1 to 7") {
            "1" { Invoke-Robot $Access }
            "2" {
                Write-Host "Devices the robot hears now:"
                Invoke-Robot "sudo $Access nearby"
                $device = Read-Word "Its address, from the list above, or its MAC address"
                $name = Read-Word "A name for it, such as Davids-laptop"
                Invoke-Robot "sudo $Access add $name $device"
            }
            "3" {
                Invoke-Robot $Access
                $name = Read-Word "The name to remove (not the one that is driving now)"
                Invoke-Robot "sudo $Access remove $name"
            }
            "4" { Invoke-Robot "sudo $Access on" }
            "5" { Invoke-Robot "sudo $Access off" }
            "6" { Install-Access }
            "7" { return }
        }
    } catch { Write-Host $_.Exception.Message -ForegroundColor Red }
}
