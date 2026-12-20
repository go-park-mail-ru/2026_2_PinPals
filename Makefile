.PHONY: help build build-auth build-pin build-user build-chat build-social run tests fmt down cover generate-mocks generate-easyjson swagger swagger-auth swagger-pin swagger-user swagger-chat generate-proto lint build-gateway

help:
	@echo "Available commands:"
	@echo "  make build          - build backend services"
	@echo "  make build-gateway  - build gateway"
	@echo "  make generate-proto - regenerate protobuf code"
	@echo "  make build-auth     - build auth service"
	@echo "  make build-pin      - build pin service"
	@echo "  make build-user     - build user service"
	@echo "  make build-chat     - build chat service"
	@echo "  make build-social   - build social service"
	@echo "  make generate-easyjson - generate JSON codecs"
	@echo "  make lint           - run golangci-lint"
	@echo "  make run            - start application with docker compose"
	@echo "  make tests          - run tests"
	@echo "  make cover          - enforce at least 60% coverage, excluding generated files"
	@echo "  make generate-mocks - regenerate repository and HTTP-handler gomock mocks"
	@echo "  make swagger        - regenerate OpenAPI docs (run after all services are merged)"
	@echo "  make fmt            - format Go code"
	@echo "  make down           - stop docker compose"

build-gateway:
	go build -buildvcs=false -o ./bin/ ./cmd/gateway

build:
	go build -buildvcs=false -o ./bin/ ./cmd/...

build-auth:
	go build -buildvcs=false -o ./bin/ ./cmd/auth_service

build-pin:
	go build -buildvcs=false -o ./bin/ ./cmd/pin_service

build-user:
	go build -buildvcs=false -o ./bin/ ./cmd/user_service

build-chat:
	go build -buildvcs=false -o ./bin/ ./cmd/chat_service

build-social:
	go build -buildvcs=false -o ./bin/ ./cmd/social_service

run:
	docker compose up --build

tests:
	go test ./...

fmt:
	gofmt -w ./cmd ./gateway ./pkg ./auth_service ./pin_service ./user_service ./chat_service ./social_service

generate-easyjson:
	go generate ./pkg/httpx ./gateway/dto ./gateway/websocket ./gateway/dto/social ./gateway/dto/festival

lint:
	golangci-lint run ./...

down:
	docker compose down

generate-mocks:
	go run go.uber.org/mock/mockgen@v0.6.0 -source=auth_service/usecase/service.go -destination=auth_service/usecase/mocks/mock_user_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=pin_service/usecase/desk_service.go -destination=pin_service/usecase/mocks/mock_desk_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=pin_service/usecase/like_service.go -destination=pin_service/usecase/mocks/mock_like_repository.go -package=mocks
	go run go.uber.org/mock/mockgen@v0.6.0 -source=user_service/usecase/service.go -destination=user_service/usecase/mocks/mock_user_repository.go -package=mocks

cover:
	bash scripts/check-coverage.sh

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


PROTOC_GEN_GO_VERSION := v1.36.12
PROTOC_GEN_GO_GRPC_VERSION := v1.6.2
GOPATH_BIN ?= $(shell go env GOPATH)/bin
PROTOC ?= protoc

generate-proto:
	GOBIN="$(GOPATH_BIN)" go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	GOBIN="$(GOPATH_BIN)" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)
	PATH="$(GOPATH_BIN):$$PATH" $(PROTOC) -I proto --go_out=. --go_opt=module=2026_2_PinPals --go-grpc_out=. --go-grpc_opt=module=2026_2_PinPals google/type/date.proto auth/v1/auth.proto user/v1/user.proto pin/v1/pin.proto chat/v1/chat.proto social/v1/social.proto festival/v1/festival.proto
