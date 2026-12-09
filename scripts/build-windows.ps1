param(
    [ValidatePattern('^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$')]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$executable = 'dist/animenow.exe'
$linkerFlags = '-s -w -H windowsgui'
$resourceDefines = @()
if ($Version) {
    $number = $Version.Substring(1)
    $major, $minor, $patch = $number.Split('.')
    if (@($major, $minor, $patch) | Where-Object { $_.Length -gt 5 -or [int]$_ -gt [uint16]::MaxValue }) {
        throw 'Cada componente de la versión de Windows debe estar entre 0 y 65535.'
    }
    $resourceDefines = @(
        "--define=ANIMENOW_MAJOR=$major",
        "--define=ANIMENOW_MINOR=$minor",
        "--define=ANIMENOW_PATCH=$patch",
        "--define=ANIMENOW_VERSION=$number"
    )
    $executable = 'dist/animenow-windows-amd64.exe'
    $linkerFlags += " -X github.com/adelylria/animenow/backend/updater.version=$Version"
}

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    & pnpm.cmd --dir frontend install --frozen-lockfile
    if ($LASTEXITCODE) { throw 'No se pudieron instalar las dependencias del frontend.' }
    & pnpm.cmd --dir frontend build
    if ($LASTEXITCODE) { throw 'Falló la compilación del frontend.' }

    $architecture = go env GOARCH
    if ($architecture -ne 'amd64') { throw 'Este script genera el paquete Windows x64.' }
    $resource = Join-Path (Get-Location) 'animenow_windows_amd64.syso'
    if (Test-Path -LiteralPath $resource) { throw "Ya existe el recurso temporal $resource" }
    try {
        & windres --target pe-x86-64 @resourceDefines -I packaging/windows -i packaging/windows/animenow.rc -o $resource
        if ($LASTEXITCODE) { throw 'Falló windres al preparar el icono y el manifiesto.' }
        New-Item -ItemType Directory -Force dist | Out-Null
        & go build -buildvcs=false -mod=readonly -tags production -trimpath "-ldflags=$linkerFlags" -o $executable .
        if ($LASTEXITCODE) { throw 'Falló la compilación de animenow.' }
    } finally {
        if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource }
    }
    Write-Output $executable
} finally {
    Pop-Location
}
