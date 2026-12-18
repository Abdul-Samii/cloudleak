.PHONY: build smoke

build:
	go build -o bin/cloudleak ./cmd/cloudleak

smoke: build
	./bin/cloudleak --help

scan: build
	./bin/cloudleak scan \
		--fixture examples/inventory.json \
		--rates examples/rates-demo.json \
