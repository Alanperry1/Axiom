.PHONY: run demo dashboard build simulate test bench

run:
	go run ./cmd/sentinel

demo:
	go run ./demo

dashboard:
	cd dashboard && npm install && npm run dev

build:
	cd dashboard && npm ci && npm run build
	mkdir -p bin
	go build -o bin/sentinel ./cmd/sentinel

simulate:
	python3 demo/simulator.py

test:
	go test -race ./...

bench:
	k6 run benchmarks/local.js
