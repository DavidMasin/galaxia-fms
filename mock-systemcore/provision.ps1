<#
Sets up a mock SystemCore (a Raspberry Pi 5 with the FIRST SystemCore image) from this Windows computer: finds the
Pi, copies this folder to it and runs install.sh there. See README.md.

    .\provision.ps1 -Team 5987
    .\provision.ps1 -Team 5987 -Pi 169.254.178.107 -HatOscillator 8000000
    .\provision.ps1 -Team 5987 -NoHat

It uses the ssh and scp that come with Windows 10 and 11, which ask for the Pi's password (systemcore) two or
three times.
#>
param(
    [Parameter(Mandatory = $true)][int]$Team,
    # The Pi's address, when you know it. Otherwise it is looked for.
    [string]$Pi = "",
    [string]$User = "systemcore",
    # The crystal beside each MCP2515 chip of the CAN HAT, in hertz.
    [int]$HatOscillator = 16000000,
    [switch]$NoHat,
    # auto, can, nt, fixed or off. Empty keeps what the Pi has.
    [string]$Voltage = ""
)

$ErrorActionPreference = "Stop"

if ($Team -lt 1 -or $Team -gt 25599) { throw "A team number is between 1 and 25599." }
foreach ($tool in "ssh", "scp") {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        throw "$tool was not found. Add 'OpenSSH Client' in Windows Settings > Optional features, or follow 'By hand' in README.md."
    }
}
if (-not (Test-Path (Join-Path $PSScriptRoot "bin\galaxia-sc-agent"))) {
    Write-Warning "bin\galaxia-sc-agent is not in this folder, so the Pi will report no battery voltage. The kit in a Galaxia FMS release has it."
}

function Test-Ssh([string]$Address) {
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $attempt = $client.BeginConnect($Address, 22, $null, $null)
        return ($attempt.AsyncWaitHandle.WaitOne(400) -and $client.Connected)
    } catch {
        return $false
    } finally {
        $client.Close()
    }
}

function Find-Pi {
    $teamAddress = "10.{0}.{1}.2" -f [math]::Floor($Team / 100), ($Team % 100)
    $candidates = @($teamAddress)
    foreach ($name in "systemcore.local", "robot.local") {
        try {
            $candidates += [System.Net.Dns]::GetHostAddresses($name) |
                Where-Object { $_.AddressFamily -eq "InterNetwork" } |
                ForEach-Object { $_.IPAddressToString }
        } catch { }
    }
    # A Pi wired straight to this computer has a 169.254 address, which Windows has seen if it ever spoke to it.
    $candidates += Get-NetNeighbor -AddressFamily IPv4 -ErrorAction SilentlyContinue |
        Where-Object { $_.IPAddress -like "169.254.*" -and $_.State -ne "Unreachable" } |
        ForEach-Object { $_.IPAddress }
    foreach ($address in ($candidates | Select-Object -Unique)) {
        Write-Host "  trying $address"
        if (Test-Ssh $address) { return $address }
    }
    return $null
}

if ($Pi -eq "") {
    Write-Host "Looking for the Pi..."
    $Pi = Find-Pi
    if (-not $Pi) {
        throw "No Pi found. Check its Ethernet cable and that it finished starting, then give its address: .\provision.ps1 -Team $Team -Pi <address>. The Driver Station shows the address once it connects."
    }
}
Write-Host "The Pi is at $Pi"

$folder = "galaxia-kit-" + (Get-Date -Format "yyyyMMdd-HHmmss")
$options = "--team $Team --hat-oscillator $HatOscillator"
if ($NoHat) { $options = "--team $Team --no-hat" }
if ($Voltage -ne "") { $options += " --voltage $Voltage" }

Write-Host "Copying the kit (password: systemcore)..."
scp -r -o StrictHostKeyChecking=accept-new "$PSScriptRoot" "${User}@${Pi}:$folder"
if ($LASTEXITCODE -ne 0) { throw "The copy failed." }

# One line for the Pi: put the folder in place, undo Windows line endings in case the files were edited here,
# and install. -t lets sudo ask for the password.
$remote = "rm -rf galaxia-mock-systemcore && mv $folder galaxia-mock-systemcore && cd galaxia-mock-systemcore && " +
    "sed -i 's/\r`$//' install.sh galaxia-systemcore.conf ca-certificates.crt sbin/* systemd/* && sudo bash install.sh $options"
Write-Host "Installing (password: systemcore, once to log in and once for sudo)..."
ssh -t -o StrictHostKeyChecking=accept-new "${User}@${Pi}" $remote
if ($LASTEXITCODE -ne 0) { throw "The install did not finish. Read the messages above." }

Write-Host ""
Write-Host "Done. Restart the Pi (ssh ${User}@${Pi} sudo reboot), then run on it: galaxia-sc check"
Write-Host ("After the restart the Pi also answers at 10.{0}.{1}.2." -f [math]::Floor($Team / 100), ($Team % 100))
