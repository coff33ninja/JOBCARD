param(
    [string]$OutputPath = ""
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not (Get-Command bun -ErrorAction SilentlyContinue)) {
        throw "Bun 1.5.0 or newer is required to build the frontend bundle."
    }
    $bunVersionText = (& bun --version).Trim()
    try {
        $bunVersion = [version]$bunVersionText
    }
    catch {
        throw "Unable to determine the Bun version: $bunVersionText"
    }
    if ($bunVersion -lt [version]"1.5.0") {
        throw "Bun 1.5.0 or newer is required for the committed lockfile; found $bunVersionText."
    }
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go is required to build the JobCard binary."
    }

    bun install --frozen-lockfile
    if ($LASTEXITCODE -ne 0) {
        throw "bun install --frozen-lockfile failed with exit code $LASTEXITCODE."
    }

    bun run build:desktop
    if ($LASTEXITCODE -ne 0) {
        throw "Frontend build failed with exit code $LASTEXITCODE."
    }

    $embedMarker = Join-Path $root "backend\cmd\jobcard\dist\.gitkeep"
    if (-not (Test-Path $embedMarker)) {
        New-Item -ItemType File -Path $embedMarker | Out-Null
    }

    if ([string]::IsNullOrWhiteSpace($OutputPath)) {
        $OutputPath = Join-Path $root "backend\jobcard.exe"
    }
    else {
        $OutputPath = [System.IO.Path]::GetFullPath($OutputPath)
    }

    $outputDirectory = Split-Path -Parent $OutputPath
    if (-not (Test-Path $outputDirectory)) {
        New-Item -ItemType Directory -Path $outputDirectory -Force | Out-Null
    }

    Push-Location (Join-Path $root "backend")
    try {
        go build -trimpath -ldflags "-H=windowsgui" -o $OutputPath ./cmd/jobcard
        if ($LASTEXITCODE -ne 0) {
            throw "Go build failed with exit code $LASTEXITCODE."
        }
    }
    finally {
        Pop-Location
    }
}
finally {
    Pop-Location
}

Write-Host "Build complete: $OutputPath"
