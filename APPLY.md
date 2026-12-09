# PinPals: automatic authentication after registration

This bundle contains the source changes for automatic authentication after successful registration.

## Apply in this order

1. Copy the files in this bundle over the files with the same relative paths in the project.
2. Delete `auth_service/usecase/service_repository_test.go`. It duplicates the GoMock repository test in `auth_service/usecase/register_repository_test.go`.
3. Regenerate protobuf code from the updated proto contract. From the project root in PowerShell:

   ```powershell
   .\scripts\generate-proto.ps1
   ```

   This is required because `AuthService.Register` now returns `AuthSessionResponse` instead of `AuthUser`. Do not edit files in `gen/` manually.

4. Format and test:

   ```powershell
   gofmt -w .\auth_service\usecase\service.go .\auth_service\delivery\grpc\server.go .\auth_service\usecase\service_test.go .\auth_service\usecase\register_repository_test.go .\gateway\auth_handler.go
   go test ./...
   ```

## Behavior after the change

- Auth Service creates and saves the user, then issues a JWT for the new user's ID.
- Register returns `AuthSessionResponse` with token and user, just like Login.
- Gateway validates the session response, creates a CSRF token, and sets the same access/CSRF cookies as Login.
- HTTP registration remains `201 Created` and returns the same user JSON object as before. The JWT is not included in the JSON body.
- Repository interfaces, DB schema, password hashing, validation, Login, Logout, and cookie middleware are not changed.

If JWT creation fails after the database insert, the user record remains created but the registration request returns an internal error. The user can retry Login; the database insert is not rolled back because token issuance is not part of the repository transaction.
