$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
    go run ./scripts/build.go @args
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}
