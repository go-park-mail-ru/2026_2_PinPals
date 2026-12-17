# Применяет роли, миграции и права. Запуск из любого места: .\db\apply.ps1
$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)   # переходим в deploy/

# .env -> переменные окружения текущей сессии
Get-Content .env | Where-Object { $_ -match '^\s*[^#\s][^=]*=' } | ForEach-Object {
    $k, $v = $_ -split '=', 2
    Set-Item -Path "env:$($k.Trim())" -Value $v.Trim()
}

function Check { if ($LASTEXITCODE -ne 0) { throw "Команда завершилась с ошибкой (код $LASTEXITCODE)" } }

Write-Host ">> копируем SQL в контейнер"
docker compose cp db/01_roles.sql postgres:/tmp/01_roles.sql; Check
docker compose cp db/02_grants.sql postgres:/tmp/02_grants.sql; Check
docker compose cp ../migrations postgres:/tmp/; Check
docker compose exec -T -u root postgres chmod -R a+rX /tmp/migrations /tmp/01_roles.sql /tmp/02_grants.sql; Check

Write-Host ">> 1. роли (админ)"
docker compose exec -T -u postgres postgres psql -U postgres -d pinpals -v ON_ERROR_STOP=1 -q `
    -v "migrator_password=$env:MIGRATOR_PASSWORD" -v "auth_svc_password=$env:AUTH_SVC_PASSWORD" `
    -v "user_svc_password=$env:USER_SVC_PASSWORD" -v "pin_svc_password=$env:PIN_SVC_PASSWORD" `
    -f /tmp/01_roles.sql
Check

Write-Host ">> 2. миграции (роль migrator)"
$exists = (docker compose exec -T -u postgres postgres psql -U postgres -d pinpals -tA `
    -c "SELECT to_regclass('public.pin') IS NOT NULL" | Out-String).Trim()
if ($exists -eq "t") {
    Write-Host "   схема уже есть - миграции пропускаем"
} else {
    $files = docker compose exec -T postgres sh -c "ls /tmp/migrations/*.sql"
    foreach ($f in $files) {
        Write-Host "   $f"
        docker compose exec -T -e "PGPASSWORD=$env:MIGRATOR_PASSWORD" postgres `
            psql -U migrator -d pinpals -v ON_ERROR_STOP=1 -q -f $f.Trim()
        Check
    }
}

Write-Host ">> 3. права сервисных ролей (админ)"
docker compose exec -T -u postgres postgres psql -U postgres -d pinpals -v ON_ERROR_STOP=1 -q -f /tmp/02_grants.sql
Check
Write-Host "готово"
