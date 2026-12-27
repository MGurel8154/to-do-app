.PHONY: build run test e2e server

build: web/node_modules
	cd web && npm run build
	go build -o takvim ./cmd/takvim

server: web/node_modules
	cd web && npm run build
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o deploy/takvim ./cmd/takvim

run: build
	./takvim serve

test: web/node_modules
	go vet ./cmd/... ./internal/... ./web
	go test ./internal/...
	cd web && npm test

e2e: web/node_modules
	cd web && npm run e2e

web/node_modules: web/package-lock.json
	cd web && npm ci && touch node_modules
