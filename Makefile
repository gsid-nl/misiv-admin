# make test   go vet and go test
# make web    build the page into web/dist, which the program takes in
# make build  the program, page included
# make deb    dist/misiv-admin_VERSION_ARCH.deb
#
# Development: misiv-server with the role admin, a key in ./dev/api-key, then
#   make dev                and open http://localhost:8094
# and for live reload of the page, also: cd web && npm run dev (port 5204).

.PHONY: test web build deb dev clean

test:
	go vet ./...
	go test ./...

web/node_modules: web/package-lock.json
	cd web && npm ci --no-fund --no-audit
	touch $@

web: web/node_modules
	cd web && npm run build
	touch web/dist/.keep

build: web
	CGO_ENABLED=0 go build -trimpath -o misiv-admin ./cmd/misiv-admin

deb: web
	scripts/build-deb.sh

dev:
	mkdir -p dev
	MISIV_ADMIN_APP_DATA_DIR=$(CURDIR)/dev go run ./cmd/misiv-admin --config /dev/null serve

clean:
	rm -rf dist misiv-admin
	find web/dist -mindepth 1 ! -name .keep -delete
