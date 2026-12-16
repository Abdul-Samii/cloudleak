.PHONY: build smoke

build:
	go build -o bin/cloudleak ./cmd/cloudleak

smoke: build
	./bin/cloudleak --help
