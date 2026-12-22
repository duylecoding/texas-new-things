.PHONY: build run dev clean

build:
	cd web && npm install && npm run build
	cd server && go build -o ../bin/texas-new-things .

run:
	STATIC_DIR=./web/dist ./bin/texas-new-things

dev-server:
	cd server && go run .

dev-web:
	cd web && npm run dev

clean:
	rm -rf bin web/dist
