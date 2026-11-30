# Builds the Camera VMS ACAP with goxisbuilder: the UI (embedded in the backend), the Go backend and the
# .eap, which lands in build/. Needs Node, Docker and goxisbuilder
# (go install github.com/Cacsjep/goxisbuilder@latest). Run it from the project folder:
#   .\build.ps1                  aarch64 (ARTPEC-8/9)
#   .\build.ps1 -Arch armv7hf    older ARTPEC-7 cameras
# Then .\deploy.ps1 installs it on the camera named in .env.
param(
  [ValidateSet('aarch64', 'armv7hf')][string]$Arch = 'aarch64',
  [string]$Sdk = '12.5.0'
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

Write-Host '1/2 UI'
npm run build
if ($LASTEXITCODE) { throw 'UI build failed' }
# The backend embeds backend/ui and serves it under /local/cameravms/ui/ (see backend/ui.go).
Get-ChildItem backend/ui -Force | Where-Object Name -ne '.gitkeep' | Remove-Item -Recurse -Force
Copy-Item dist/* backend/ui -Recurse

Write-Host "2/2 ACAP ($Arch, SDK $Sdk)"
# The Dockerfile is goxisbuilder's plus the manifest schema 2.2.0 (see its header). The build context is
# this folder; everything the backend does not need stays out of it.
if (Test-Path build) { Get-ChildItem build -Filter *.eap | Remove-Item }
goxisbuilder -dockerfile ./Dockerfile -appdir backend -sdk $Sdk -arch $Arch -upx=false `
  -ignore '.git .env node_modules src dist build public _to_delete backend/localdata backend/dev.json'
if ($LASTEXITCODE) { throw 'goxisbuilder failed' }
Get-ChildItem build -Filter *.eap | ForEach-Object { Write-Host "Built $($_.FullName)" }
