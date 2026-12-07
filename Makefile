.PHONY: help build build-auth build-pin build-user build-chat run tests fmt up down cover generate-mocks swagger swagger-auth swagger-pin swagger-user swagger-chat generate-proto

help:
	@echo "Available commands:"
	@echo "  make build          - build backend services"
	@echo "  make build-auth     - build auth service"
	@echo "  make build-pin      - build pin service"
	@echo "  make build-user     - build user service"
	@echo "  make build-chat     - build chat service"
	@echo "  make run            - start application with docker compose"
	@echo "  make tests          - run tests"
	@echo "  make cover          - show coverage, excluding generated mocks; fail at <= 60%"
	@echo "  make generate-mocks - regenerate repository and HTTP-handler gomock mocks"
	@echo "  make generate-proto - regenerate typed Go protobuf and gRPC code"
	@echo "  make swagger        - regenerate OpenAPI docs (run after all services are merged)"
	@echo "  make fmt            - format Go code"
	@echo "  make down           - stop docker compose"

build:
	go build ./cmd/...

build-auth:
	go build ./cmd/auth_service

build-pin:
	go build ./cmd/pin_service

build-user:
	go build ./cmd/user_service

build-chat:
	go build ./cmd/chat_service

run:
	docker compose up --build

tests:
	go test ./...

fmt:
	gofmt -w ./cmd ./pkg ./auth_service ./pin_service ./user_service ./chat_service

down:
	docker compose down

generate-mocks:
	go run go.uber.org/mock/mockgen@v0.6.0 -source=auth_service/usecase/service.go -destination=auth_service/usecase/mocks/mock_user_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=pin_service/usecase/desk_service.go -destination=pin_service/usecase/mocks/mock_desk_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=pin_service/usecase/like_service.go -destination=pin_service/usecase/mocks/mock_like_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=user_service/usecase/service.go -destination=user_service/usecase/mocks/mock_user_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -destination=auth_service/delivery/http/mocks/mock_token_revoker.go -package=mocks 2026_2_PinPals/auth_service/delivery/http TokenRevoker
	go run go.uber.org/mock/mockgen@v0.6.0 -destination=pin_service/delivery/http/mocks/mock_desk_service.go -package=mocks 2026_2_PinPals/pin_service/delivery/http DeskService
	go run go.uber.org/mock/mockgen@v0.6.0 -destination=pin_service/delivery/http/mocks/mock_like_service.go -package=mocks 2026_2_PinPals/pin_service/delivery/http LikeService
	go run go.uber.org/mock/mockgen@v0.6.0 -source=user_service/delivery/http/handler.go -destination=user_service/delivery/http/mocks/mock_user_interfaces.go -package=mocks

cover:
	@go test -coverprofile=coverage.raw.out ./...
	@grep -vE '(^|/)mocks/|mock_[^:]*\.go:' coverage.raw.out > coverage.out
	@go tool cover -func=coverage.out
	@coverage=$$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%", "", $$3); print $$3}'); \
	 echo "Total coverage (generated mocks excluded): $$coverage%"; \
	 awk -v coverage="$$coverage" 'BEGIN { if (coverage+0 <= 60.0) { print "Coverage must be greater than 60%"; exit 1 } }'

# OpenAPI documentation is generated after the delivery/use-case refactoring.
swagger: swagger-auth swagger-pin swagger-user swagger-chat

swagger-auth:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -d cmd/auth_service,auth_service -o docs/auth --parseDependency --parseInternal

swagger-pin:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -d cmd/pin_service,pin_service -o docs/pin --parseDependency --parseInternal

swagger-user:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -d cmd/user_service,user_service -o docs/user --parseDependency --parseInternal

swagger-chat:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -d cmd/chat_service,chat_service -o docs/chat --parseDependency --parseInternal


# Каталог стандартных google/protobuf/*.proto. Для нестандартной установки:
# make generate-proto PROTOC_INCLUDE=/path/to/protoc/include
PROTOC_INCLUDE ?= /usr/include

generate-proto:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
	PATH="$(shell go env GOPATH)/bin:$$PATH" protoc -I . -I "$(PROTOC_INCLUDE)" --go_out=. --go_opt=module=2026_2_PinPals --go-grpc_out=. --go-grpc_opt=module=2026_2_PinPals proto/auth/v1/auth.proto proto/user/v1/user.proto proto/pin/v1/pin.proto proto/chat/v1/chat.proto

# Windows PowerShell: .\scripts\generate-proto.ps1
