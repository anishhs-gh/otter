BINARY  := otter
LDFLAGS := -s -w
GOFLAGS := -trimpath

.PHONY: build test vet fmt install clean release

build:
	go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/otter

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

install: build
	install -m 0755 $(BINARY) /usr/local/bin/$(BINARY)

clean:
	rm -f $(BINARY)

# Static cross-platform builds; .gz copies cut downloads to about a third.
release:
	GOOS=linux   GOARCH=amd64 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64   ./cmd/otter
	GOOS=linux   GOARCH=arm64 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64   ./cmd/otter
	GOOS=darwin  GOARCH=amd64 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64  ./cmd/otter
	GOOS=darwin  GOARCH=arm64 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64  ./cmd/otter
	GOOS=windows GOARCH=amd64 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe ./cmd/otter
	cd dist && for f in $(BINARY)-*; do case $$f in *.gz) ;; *) gzip -9 -kf $$f ;; esac; done
