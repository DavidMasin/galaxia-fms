package fieldctl

// The PowerShell the shared folder runs on Windows. Values come in through environment variables, never pasted into
// the script, so a password or a folder with a quote in it cannot break out of its string.

// shareDescription marks the shares this app made, so it never takes down one it did not.
const shareDescription = "Galaxia shared folder"

// shareSetupScript makes the folder, the two accounts (hidden from the sign-in screen), gives them the folder, starts
// Windows' file sharing and shares the folder as GALAXIA_SHARE_NAME, replacing a share of the app's own under that
// or another name. It turns off Windows' own file-sharing firewall rules: they let the whole network in, and the
// app's rule lets in only the addresses the Network tab allows.
const shareSetupScript = `
$ErrorActionPreference = 'Stop'
$folder = $env:GALAXIA_SHARE_FOLDER
$name = $env:GALAXIA_SHARE_NAME
$computer = $env:COMPUTERNAME
$description = '` + shareDescription + `'
$accounts = @(@('` + ShareReadUser + `', $env:GALAXIA_SHARE_READ), @('` + ShareWriteUser + `', $env:GALAXIA_SHARE_WRITE))
New-Item -ItemType Directory -Force -Path $folder | Out-Null
foreach ($account in $accounts) {
  $password = ConvertTo-SecureString $account[1] -AsPlainText -Force
  if (Get-LocalUser -Name $account[0] -ErrorAction SilentlyContinue) {
    Set-LocalUser -Name $account[0] -Password $password -PasswordNeverExpires $true -AccountNeverExpires
    Enable-LocalUser -Name $account[0]
  } else {
    New-LocalUser -Name $account[0] -Password $password -PasswordNeverExpires -UserMayNotChangePassword ` + "`" + `
      -AccountNeverExpires -Description $description | Out-Null
  }
}
$list = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\SpecialAccounts\UserList'
if (-not (Test-Path $list)) { New-Item -Path $list -Force | Out-Null }
foreach ($account in $accounts) {
  New-ItemProperty -Path $list -Name $account[0] -Value 0 -PropertyType DWord -Force | Out-Null
}
& icacls $folder /grant "$computer\` + ShareReadUser + `:(OI)(CI)RX" "$computer\` + ShareWriteUser + `:(OI)(CI)M" | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Windows did not give the two accounts the folder (icacls failed)." }
Set-Service -Name LanmanServer -StartupType Automatic
Start-Service -Name LanmanServer
$existing = Get-SmbShare -Name $name -ErrorAction SilentlyContinue
if ($existing -and $existing.Description -ne $description) {
  throw "This computer already shares another folder as '$name'. Choose another name."
}
Get-SmbShare | Where-Object { $_.Description -eq $description } | ForEach-Object { Remove-SmbShare -Name $_.Name -Force }
$admins = (New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-32-544').Translate(` + "`" + `
  [System.Security.Principal.NTAccount]).Value
New-SmbShare -Name $name -Path $folder -Description $description -ReadAccess "$computer\` + ShareReadUser + `" ` + "`" + `
  -ChangeAccess "$computer\` + ShareWriteUser + `" -FullAccess $admins | Out-Null
Get-NetFirewallRule -Name 'FPS-SMB-In-TCP', 'FPS-SMB-In-TCP-NoScope' -ErrorAction SilentlyContinue |
  Disable-NetFirewallRule
`

// shareRemoveScript stops sharing the app's folder and turns its accounts off. The folder and its files stay.
const shareRemoveScript = `
$ErrorActionPreference = 'Stop'
$description = '` + shareDescription + `'
Get-SmbShare | Where-Object { $_.Description -eq $description } | ForEach-Object { Remove-SmbShare -Name $_.Name -Force }
foreach ($name in '` + ShareReadUser + `', '` + ShareWriteUser + `') {
  if (Get-LocalUser -Name $name -ErrorAction SilentlyContinue) { Disable-LocalUser -Name $name }
}
`

// shareFirewallRule is the name of the firewall rule that lets the allowed addresses reach the shared folder.
const shareFirewallRule = "Galaxia FMS (shared folder)"
