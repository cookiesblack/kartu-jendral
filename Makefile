.PHONY: build web test test-db

# Satu binary berisi server dan frontend.
build: web
	go build -o bin/jendral ./cmd/jendral

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci
	touch web/node_modules

test:
	go vet ./...
	go test -race ./...

# Ikut menguji MySQL. Isi database TEST_DB_NAME akan dihapus.
test-db:
	TEST_DB_NAME=jendral_test go test -race -count=1 ./internal/store
