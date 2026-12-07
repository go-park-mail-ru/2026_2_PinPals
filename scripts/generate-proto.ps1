
$ErrorActionPreference = 'Stop'

# Run from the repository root, regardless of the current working directory.
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot

try {
    $protocCommand = Get-Command protoc -ErrorAction SilentlyContinue
    if ($null -eq $protocCommand) {
        throw 'protoc was not found. Install the Protocol Buffers compiler and add protoc.exe to PATH.'
    }

    $goCommand = Get-Command go -ErrorAction SilentlyContinue
    if ($null -eq $goCommand) {
        throw 'go was not found. Install Go and add go.exe to PATH.'
    }

    Write-Host 'Installing protobuf code generators...' -ForegroundColor Cyan

    & go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
    if ($LASTEXITCODE -ne 0) {
        throw 'Failed to install protoc-gen-go.'
    }

    & go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
    if ($LASTEXITCODE -ne 0) {
        throw 'Failed to install protoc-gen-go-grpc.'
    }

    $goPathOutput = & go env GOPATH
    if ($LASTEXITCODE -ne 0) {
        throw 'Failed to determine GOPATH.'
    }

    $goPath = ($goPathOutput | Select-Object -First 1).Trim()
    if ([string]::IsNullOrWhiteSpace($goPath)) {
        throw 'GOPATH is empty.'
    }

    $goBin = Join-Path $goPath 'bin'
    if (-not (Test-Path $goBin)) {
        throw "Go binary directory was not found: $goBin"
    }

    $env:PATH = "$goBin;$env:PATH"

    # Find standard google/protobuf/*.proto files.
    $includePath = $env:PROTOC_INCLUDE

    if ([string]::IsNullOrWhiteSpace($includePath)) {
        $protocPath = $protocCommand.Source
        if ([string]::IsNullOrWhiteSpace($protocPath)) {
            $protocPath = $protocCommand.Path
        }

        if (-not [string]::IsNullOrWhiteSpace($protocPath)) {
            $protocDirectory = Split-Path -Parent $protocPath
            $protocRoot = Split-Path -Parent $protocDirectory
            $candidateIncludePath = Join-Path $protocRoot 'include'

            if (Test-Path $candidateIncludePath) {
                $includePath = $candidateIncludePath
            }
        }
    }

    if (-not [string]::IsNullOrWhiteSpace($includePath)) {
        if (-not (Test-Path $includePath)) {
            throw "PROTOC_INCLUDE directory was not found: $includePath"
        }
    }

    $protoFiles = @(
        'proto/auth/v1/auth.proto',
        'proto/user/v1/user.proto',
        'proto/pin/v1/pin.proto',
        'proto/chat/v1/chat.proto'
    )

    foreach ($protoFile in $protoFiles) {
        if (-not (Test-Path $protoFile)) {
            throw "Proto file was not found: $protoFile"
        }
    }

    $protocArgs = @('-I', '.')
    if (-not [string]::IsNullOrWhiteSpace($includePath)) {
        $protocArgs += @('-I', $includePath)
    }

    $protocArgs += @(
        '--go_out=.',
        '--go_opt=module=2026_2_PinPals',
        '--go-grpc_out=.',
        '--go-grpc_opt=module=2026_2_PinPals'
    )
    $protocArgs += $protoFiles

    Write-Host 'Generating Go protobuf and gRPC files...' -ForegroundColor Cyan
    & protoc @protocArgs

    if ($LASTEXITCODE -ne 0) {
        throw 'protoc failed to generate the Go files.'
    }

    Write-Host 'Generation completed. Run: go test ./...' -ForegroundColor Green
}
finally {
    Pop-Location
}
