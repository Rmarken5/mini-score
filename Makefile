GO ?= go
BIN_DIR ?= $(CURDIR)/bin

GOLANGCI_LINT_VERSION ?= v2.16.0
GOVULNCHECK_VERSION ?= v1.11.0
GOLANGCI_LINT := $(BIN_DIR)/golangci-lint
GOVULNCHECK := $(BIN_DIR)/govulncheck

$(BIN_DIR):
	mkdir -p $(BIN_DIR)

$(GOLANGCI_LINT): | $(BIN_DIR)
	GOBIN=$(BIN_DIR) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(GOVULNCHECK): | $(BIN_DIR)
	GOBIN=$(BIN_DIR) $(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

.PHONY: tools
tools: $(GOLANGCI_LINT) $(GOVULNCHECK)

.PHONY: fmt
fmt: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) fmt ./...

.PHONY: fmt-check
fmt-check: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) fmt --diff ./...

.PHONY: vet
vet:
	$(GO) vet ./...

.PHONY: lint
lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run ./...

.PHONY: vuln
vuln: $(GOVULNCHECK)
	$(GOVULNCHECK) ./...

.PHONY: test
test:
	$(GO) test ./...

.PHONY: check
check: fmt-check vet lint test

.PHONY: docker-build-service
docker-build-service:
	docker build -f ./dockerfiles/service.Dockerfile . -t us-central1-docker.pkg.dev/small-biz-template/mini-score/service:$(shell date +%Y%m%d%H%M%S) -t us-central1-docker.pkg.dev/small-biz-template/mini-score/service:latest

.PHONY: docker-run-service
docker-run-service:
	docker run --rm -p 8081:8080 -e POSTGRES_USER=user \
                                 -e POSTGRES_SSL_MODE=disable \
                                 -e POSTGRES_DATABASE=postgres \
                                 -e POSTGRES_HOST=host.docker.internal \
                                 -e POSTGRES_PORT=5432 \
                                 -e POSTGRES_PASSWORD=password \
                                 us-central1-docker.pkg.dev/small-biz-template/mini-score/service:latest

.PHONY: docker-build-database
docker-build-database:
	docker build -f ./dockerfiles/database.Dockerfile . -t gcr.io/small-biz-template/markenshop/mini-score-db:latest

.PHONY: docker-run-database
docker-run-database:
	docker run --rm -d -p 5432:5432 -v mini-score-db:/var/lib/postgresql/data -t gcr.io/small-biz-template/markenshop/mini-score-db:latest

.PHONY: docker-build-nflscheduler
docker-build-nflscheduler:
	docker build -f ./dockerfiles/nflscheduler.Dockerfile . -t gcr.io/small-biz-template/markenshop/nflscheduler:latest -t gcr.io/small-biz-template/markenshop/nflscheduler:$(shell date +%Y%m%d%H%M%S)

.PHONY: docker-run-nflscheduler
docker-run-nflscheduler:
	docker run --rm -e POSTGRES_USER=user \
                               -e POSTGRES_SSL_MODE=disable \
                               -e POSTGRES_DATABASE=postgres \
                               -e POSTGRES_HOST=host.docker.internal \
                               -e POSTGRES_PORT=5432 \
                               -e POSTGRES_PASSWORD=password \
                                gcr.io/small-biz-template/markenshop/nflscheduler:latest

.PHONY: docker-build-all
docker-build-all: docker-build-service docker-build-nflscheduler docker-build-database

.PHONY: compose-up
compose-up:
	docker compose up --build -d

.PHONY: compose-down
compose-down:
	docker compose down

.PHONY: compose-logs
compose-logs:
	docker compose logs -f

.PHONY: compose-ps
compose-ps:
	docker compose ps

.PHONY: migrate-up
migrate-up:
	migrate -path ./service/internal/nfl/logic/internal/data-access/db/migrations -database "${NFL_CONNECTION_STRING}" up

.PHONY: migrate-down
migrate-down:
	migrate -path ./service/internal/nfl/logic/internal/data-access/db/migrations -database "${NFL_CONNECTION_STRING}" down

.PHONY: gen
gen:
	find . -name "*_mock.go" -type f -delete
	go generate ./...
