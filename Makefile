.PHONY: build smoke scan demo demo-json test lint

FIXTURE_ARGS = --fixture examples/inventory.json --rates examples/rates-demo.json

build:
	go build -o bin/cloudleak ./cmd/cloudleak

smoke: build
	./bin/cloudleak --help

scan: demo

demo: build
	./bin/cloudleak scan $(FIXTURE_ARGS)

# Keep stdout valid JSON for redirection and pipelines.
demo-json:
	@go build -o bin/cloudleak ./cmd/cloudleak
	@./bin/cloudleak scan $(FIXTURE_ARGS) --format json

test:
	go test -count=1 ./...

lint:
	@files=$$(gofmt -l cmd internal tests) || exit 1; \
	if [ -n "$$files" ]; then printf 'Run gofmt on:\n%s\n' "$$files"; exit 1; fi
	go vet ./...
