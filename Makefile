.PHONY: build build-server build-client generate-key clean run-server

build: build-server build-client

build-server:
	@echo "Building bastion server..."
	go build -o bin/bastion-server ./cmd/server

build-client:
	@echo "Building bastion client..."
	go build -o bin/bastion-client ./cmd/client

generate-key:
	@if [ ! -f host_key ]; then \
		echo "Generating host key..."; \
		ssh-keygen -t rsa -b 4096 -f host_key -N "" -C "bastion-host-key"; \
	fi

run-server: generate-key build-server
	@echo "Starting bastion server..."
	./bin/bastion-server

clean:
	rm -f bin/bastion-server bin/bastion-client
	rm -f host_key host_key.pub

deps:
	go mod download
	go mod tidy

