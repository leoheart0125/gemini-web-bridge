BINARY := bin/gemini-web-bridge
LAUNCHD_LABEL := local.gemini-web-bridge
LAUNCHD_PLIST := deploy/$(LAUNCHD_LABEL).plist
LAUNCHD_DEST := $(HOME)/Library/LaunchAgents/$(LAUNCHD_LABEL).plist
INSTALL_BIN := $(HOME)/.local/bin/gemini-web-bridge

.PHONY: build run test lint tidy install-launchd uninstall-launchd clean

build:
	@mkdir -p bin
	go build -o $(BINARY) ./cmd/bridge

run:
	go run ./cmd/bridge

test:
	go test -race -v ./...

lint:
	go vet ./...
	@unformatted=$$(gofmt -l cmd internal); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

tidy:
	go mod tidy

install-launchd: build
	./deploy/install-launchd.sh

uninstall-launchd:
	./deploy/uninstall-launchd.sh

clean:
	rm -rf bin
