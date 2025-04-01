#!/bin/bash

# Build script that suppresses the duplicate libraries warning

go build -ldflags="-extldflags=-Wl,-no_warn_duplicate_libraries" -o productDemo cmd/productDemo/main.go

if [ $? -eq 0 ]; then
    echo "Build successful! Run with ./productDemo"
else
    echo "Build failed."
fi 