export CGO_ENABLED := 1
.DEFAULT_GOAL := prepare
.PHONY: prepare build dev test xtapp test-device xtapp-preview check lint-device fmt-device test-go

.PHONY: check-magpie
check-magpie:
	go run ./cmd/check-magpie

xtapp-preview:
	python3 -I xtapp/preview.py

prepare:
	npm ci --prefix web --ignore-scripts --no-audit --no-fund
	npm run --prefix web build
	go build -trimpath -o resources/inkperch-hook ./cmd/hook

build: prepare
	mygo build -skip-dmg

dev: prepare
	mygo dev

test: prepare
	$(MAKE) test-go

test-go:
	go test -race -count=1 ./...
	go vet ./...

# Keep tests out of the Studio watch directory.
test-device:
	python3 -I xtapp/preview.py --test
	lua xtapp/test.lua build/xtapp-test

lint-device:
	@for f in xtapp/*.lua xtapp/app/*.lua xtapp/app/*/*.lua; do luac -p "$$f" || exit 1; done
	stylua --check xtapp
	lua-language-server --check="$(CURDIR)/xtapp" --logpath="$(CURDIR)/build/luals" --checklevel=Warning --check_format=pretty

fmt-device:
	stylua --verify xtapp

check: lint-device test-device test-go
	npm run --prefix web build

xtapp:
	@test -f "$(PACKAGER)" || { printf '指定官方打包器：make xtapp PACKAGER=/path/to/tools/lua_app_packager/pack.py\n'; exit 1; }
	mkdir -p dist
	python3 "$(PACKAGER)" xtapp/app --out dist/InkPerch.xtapp
