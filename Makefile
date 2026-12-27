.PHONY: check go-check ui build
check: go-check ui
go-check:
	set -e; for dir in contracts/* desk; do if test -f "$$dir/go.mod"; then (cd "$$dir" && go vet ./... && go test -race ./...); fi; done
ui:
	pnpm -C web-ui run test:unit
	pnpm -C web-ui run build
build:
	cd desk && go build -o ../anx-desk ./cmd/anx-desk
