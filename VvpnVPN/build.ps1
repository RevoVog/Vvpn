$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
go build -o vvpn.exe ./cmd/vvpn
Write-Host "Built vvpn.exe"
