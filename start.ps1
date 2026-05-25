$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$backend = Join-Path $root "flowvid-backend"
$frontend = Join-Path $root "flowvid-frontend"

Write-Host "Starting FlowVid backend and frontend..." -ForegroundColor Cyan

Start-Process pwsh -ArgumentList "-NoExit", "-Command", "Set-Location -Path `"$backend`"; go run ." | Out-Null
Start-Process pwsh -ArgumentList "-NoExit", "-Command", "Set-Location -Path `"$frontend`"; if (-not (Test-Path node_modules)) { npm install }; npm run dev" | Out-Null

Write-Host "Done. Backend: http://localhost:8080  Frontend: http://localhost:5173" -ForegroundColor Green
