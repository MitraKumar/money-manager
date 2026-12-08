PROJECT ?=
REGION ?=
SERVICE ?= money-manager

.DEFAULT_GOAL := build
.PHONY: install build run dev check deploy

install:
	npm --prefix web ci

build: install
	npm --prefix web run build

run: build
	go run ./cmd/server

dev:
	npm --prefix web run dev

check: build
	npm --prefix web test
	go test ./...
	go vet ./...

deploy:
	@test -n "$(PROJECT)" && test -n "$(REGION)" || { echo "Set PROJECT and REGION to your Cloud Run target." >&2; exit 1; }
	gcloud run deploy "$(SERVICE)" --project "$(PROJECT)" --region "$(REGION)" --source .
