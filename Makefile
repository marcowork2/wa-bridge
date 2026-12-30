MIN_COVERAGE := 90.0
FUZZTIME     ?= 20s

.PHONY: all check build install lint test cover fuzz vuln image smoke clean
all: check build

check: lint cover vuln ## everything a pull request must pass, except fuzzing

build:
	CGO_ENABLED=0 go build -trimpath -o bin/wa ./cmd/wa

install:
	CGO_ENABLED=0 go install -trimpath ./cmd/wa

lint:
	go mod tidy -diff
	golangci-lint run

test:
	go test -race -shuffle=on ./...

cover: ## tests with the coverage gate
	go test -race -shuffle=on -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	./scripts/coverage-gate.sh coverage.out $(MIN_COVERAGE)

fuzz:
	go test ./internal/safetext -run '^$$' -fuzz FuzzSafeText -fuzztime $(FUZZTIME)

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

image:
	docker build -t wa-bridge .

smoke: image ## use the image as a user would
	./scripts/smoke.sh wa-bridge

clean:
	rm -rf bin dist coverage.out
