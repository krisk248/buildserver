VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: build install clean test

build:
	go build $(LDFLAGS) -o bin/buildserver ./cmd/buildserver

install: build
	sudo cp bin/buildserver /usr/local/bin/
	sudo mkdir -p /etc/buildserver/projects
	sudo mkdir -p /var/lib/buildserver
	sudo mkdir -p /var/log/buildserver/builds
	@if [ ! -f /etc/buildserver/config.toml ]; then \
		sudo cp configs/config.example.toml /etc/buildserver/config.toml; \
	fi

clean:
	rm -rf bin/

test:
	go test -v ./...
