.PHONY: build install test vet fmt release clean

VERSION ?= 0.2.0
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/kwik ./cmd/kwik

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/kwik

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

release:
	for os in linux darwin windows; do for arch in amd64 arm64; do \
	  ext=""; [ $$os = windows ] && ext=".exe"; \
	  mkdir -p dist/$$os-$$arch; \
	  GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$$os-$$arch/kwik$$ext ./cmd/kwik; \
	done; done

clean:
	rm -rf bin dist
