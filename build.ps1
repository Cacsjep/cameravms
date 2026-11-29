# Builds the Camera VMS ACAP: the UI, the Go backend for the camera, and the .eap package.
# Needs Node, Go 1.22 or later and Docker. Run it from the project folder:  .\build.ps1
param(
  [string]$Arch = 'aarch64',
  [string]$Sdk = 'axisecp/acap-native-sdk:12.2.0-aarch64-ubuntu24.04'
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

Write-Host '1/3 UI'
npm run build
if ($LASTEXITCODE) { throw 'UI build failed' }
if (Test-Path acap/html) { Remove-Item acap/html -Recurse -Force }
Copy-Item dist acap/html -Recurse

Write-Host '2/3 Backend'
$env:GOOS = 'linux'; $env:CGO_ENABLED = '0'
$env:GOARCH = if ($Arch -eq 'armv7hf') { 'arm' } else { 'arm64' }
if ($Arch -eq 'armv7hf') { $env:GOARM = '7' }
try {
  go build -C backend -trimpath -ldflags '-s -w' -o ../acap/cameravms .
  if ($LASTEXITCODE) { throw 'Backend build failed' }
} finally {
  Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED, Env:GOARM -ErrorAction SilentlyContinue
}

Write-Host '3/3 Package'
Get-ChildItem acap -Filter *.eap | Remove-Item
docker run --rm -v "${PWD}/acap:/opt/app" -w /opt/app $Sdk acap-build --build no-build .
if ($LASTEXITCODE) { throw 'Packaging failed' }
Get-ChildItem acap -Filter *.eap | ForEach-Object { Write-Host "Built $($_.FullName)" }
