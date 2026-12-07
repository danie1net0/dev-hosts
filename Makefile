BINARY := devhosts
SHORT_BINARY := dh
PACKAGE := ./cmd/devhosts
BIN_DIRECTORY := bin
LOCAL_BIN_DIRECTORY := ~/.local/bin
LINUX_ARCHITECTURE ?= arm64
LINUX_BINARY := $(BIN_DIRECTORY)/$(BINARY)-linux-$(LINUX_ARCHITECTURE)
MACHINES ?= debian fedora arch ubuntu

.PHONY: run build linux run-linux install test vet lint fmt check clean

run:
	go run $(PACKAGE) $(ARGS)

build:
	go build -o $(BIN_DIRECTORY)/$(BINARY) $(PACKAGE)

linux:
	GOOS=linux GOARCH=$(LINUX_ARCHITECTURE) go build -o $(LINUX_BINARY) $(PACKAGE)

run-linux: linux
	@for machine in $(MACHINES); do \
		echo "== $$machine"; \
		orb -m $$machine ./$(LINUX_BINARY) || exit 1; \
	done

install:
	mkdir -p $(LOCAL_BIN_DIRECTORY)
	go build -o $(LOCAL_BIN_DIRECTORY)/$(BINARY) $(PACKAGE)
	ln -sf $(BINARY) $(LOCAL_BIN_DIRECTORY)/$(SHORT_BINARY)

test:
	go test -race -cover ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...

check: vet lint test
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "arquivos sem gofmt:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

clean:
	rm -rf $(BIN_DIRECTORY)
