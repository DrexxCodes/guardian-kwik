.PHONY: build install test vet fmt smoke release clean

VERSION ?= 0.1.0
LDFLAGS := -s -w -X github.com/drexx-technologies/guardian/internal/version.Version=$(VERSION)

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/gdrn ./cmd/gdrn
	go build -ldflags "$(LDFLAGS)" -o bin/guardian-server ./cmd/guardian-server

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/gdrn ./cmd/guardian-server

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

smoke:
	./scripts/smoke.sh

release:
	for os in linux darwin windows; do for arch in amd64 arm64; do \
	  ext=""; [ $$os = windows ] && ext=".exe"; \
	  mkdir -p dist/$$os-$$arch; \
	  GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$$os-$$arch/gdrn$$ext ./cmd/gdrn; \
	  GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$$os-$$arch/guardian-server$$ext ./cmd/guardian-server; \
	done; done

clean:
	rm -rf bin dist
