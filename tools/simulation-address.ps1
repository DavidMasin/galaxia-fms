# Gives this computer the address 10.0.100.5, where the FRC Driver Station and the FIRST Driver Station look for the
# FMS, so that a driver station on this computer links to the Galaxia FMS that start-simulation.bat starts. Without
# it the driver station never finds the FMS and shows no link on Match Play.
#
# The address goes on the adapter this computer reaches the internet through, only until Windows restarts, and is
# never used for this computer's own traffic. "-Remove" takes it off sooner. Do not keep it when this computer joins
# the real field network, where the FMS computer has that address.
param([switch]$Remove)

$ErrorActionPreference = 'Stop'
$address = '10.0.100.5'

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
	[Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) {
	# Adding an address needs an administrator; Windows asks once.
	$arguments = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "`"$PSCommandPath`"")
	if ($Remove) { $arguments += '-Remove' }
	Start-Process powershell -Verb RunAs -Wait -ArgumentList $arguments
	exit
}

$existing = Get-NetIPAddress -AddressFamily IPv4 -IPAddress $address -ErrorAction SilentlyContinue
if ($Remove) {
	if ($existing) {
		$existing | Remove-NetIPAddress -Confirm:$false
		Write-Host "Took $address off $($existing.InterfaceAlias)."
	} else {
		Write-Host "This computer does not have $address."
	}
	exit
}
if ($existing) {
	Write-Host "This computer already has $address (on $($existing.InterfaceAlias))."
	exit
}

$route = Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue |
	Where-Object { (Get-NetAdapter -InterfaceIndex $_.ifIndex -ErrorAction SilentlyContinue).Status -eq 'Up' } |
	Sort-Object RouteMetric | Select-Object -First 1
if (-not $route) {
	Write-Host "No network adapter is connected, and Windows only uses an address on a connected one."
	Write-Host "Connect to Wi-Fi or plug in a cable, then start the simulation again."
	Read-Host "Press Enter to close"
	exit 1
}
$alias = (Get-NetAdapter -InterfaceIndex $route.ifIndex).Name
if ((Get-NetIPInterface -InterfaceIndex $route.ifIndex -AddressFamily IPv4).Dhcp -eq 'Enabled') {
	# An adapter that gets its address by DHCP takes a second, fixed one only with this on.
	netsh interface ipv4 set interface interface="$alias" dhcpstaticipcoexistence=enabled | Out-Null
}
netsh interface ipv4 add address name="$alias" address=$address mask=255.255.255.255 store=active skipassource=true
if (-not (Get-NetIPAddress -AddressFamily IPv4 -IPAddress $address -ErrorAction SilentlyContinue)) {
	Write-Host "Windows did not add $address to $alias."
	Read-Host "Press Enter to close"
	exit 1
}
Write-Host "Added $address to $alias until Windows restarts."
