
$ErrorActionPreference = 'Stop'

$goPath = go env GOPATH
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($goPath)) {
    throw 'Failed to determine GOPATH.'
}

$goBin = Join-Path $goPath 'bin'
$env:PATH = $goBin + [IO.Path]::PathSeparator + $env:PATH

Write-Host 'Installing protoc Go plugins...'
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
if ($LASTEXITCODE -ne 0) {
    throw 'Failed to install protoc-gen-go.'
}

go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
if ($LASTEXITCODE -ne 0) {
    throw 'Failed to install protoc-gen-go-grpc.'
}

Write-Host 'Generating protobuf code...'
protoc -I proto --go_out=. --go_opt=module=2026_2_PinPals --go-grpc_out=. --go-grpc_opt=module=2026_2_PinPals google/type/date.proto auth/v1/auth.proto user/v1/user.proto pin/v1/pin.proto chat/v1/chat.proto social/v1/social.proto festival/v1/festival.proto
if ($LASTEXITCODE -ne 0) {
    throw 'Protobuf code generation failed.'
}

Write-Host 'Protobuf code generation completed successfully.'
