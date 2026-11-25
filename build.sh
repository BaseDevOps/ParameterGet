#!/bin/bash
set -euo pipefail

BUILD_DIR=bin
NAME=aws-env

mkdir -p "$BUILD_DIR"

build() {
    local goos=$1
    local goarch=$2
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
        go build -trimpath -ldflags="-s -w" -o "$BUILD_DIR/$NAME-$goos-$goarch" .
}

build linux amd64
build linux arm64
build linux 386
build darwin amd64
build windows amd64
build windows 386
