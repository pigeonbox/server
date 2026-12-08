.PHONY: build run test vet clean docker-build release

APP_NAME=pigeonbox-server
MAIN_PATH=./cmd/server

# 本地开发需 sibling checkout: ../contracts ../core ../frontend(Docker 构建上下文为上级目录)

build:
	go build -o bin/$(APP_NAME) $(MAIN_PATH)

# run（server#160）：出厂 config.yaml 的 user.jwt_secret 为空（core fail-fast
# 会拒绝黑名单占位值），本地开发注入一次性随机密钥——新克隆直接 make run 可起。
run:
	PB_JWT_SECRET=$$(openssl rand -hex 32 2>/dev/null || head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n') \
		go run $(MAIN_PATH) --config ./configs/config.yaml

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin/ logs/ data/*.db

docker-build:
	docker build -f server/Dockerfile -t $(APP_NAME):latest ..

release:
	docker build -f server/Dockerfile \
		--build-arg VERSION=$(shell git describe --tags --always 2>/dev/null || echo dev) \
		--build-arg COMMIT=$(shell git rev-parse --short HEAD) \
		--build-arg BUILD_TIME=$(shell date -u +%Y-%m-%dT%H:%M:%SZ) \
		-t $(APP_NAME):$(shell git describe --tags --always 2>/dev/null || echo dev) ..
