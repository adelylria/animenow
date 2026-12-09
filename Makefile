.PHONY: install frontend dev test build windows macos

ifeq ($(OS),Windows_NT)
PNPM := pnpm.cmd
PACKAGE := windows
else
PNPM := pnpm
PACKAGE := macos
endif

install:
	$(PNPM) --dir frontend install --frozen-lockfile
	go mod download

frontend: install
	$(PNPM) --dir frontend build

dev: frontend
	go run .

test: frontend
	go test ./...
	$(PNPM) --dir frontend test

build: $(PACKAGE)

windows:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/build-windows.ps1

macos:
	sh scripts/build-macos.sh

-include Makefile.local
