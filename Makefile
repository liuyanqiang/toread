.DEFAULT_GOAL := help

GOARCH ?= amd64
export GOTELEMETRY := off

ENV ?= test
ifneq ($(value ENV),test)
ifneq ($(value ENV),prod)
$(error ENV 仅支持 test 或 prod)
endif
endif

.PHONY: help install db-init dev preview check test build prod build-frontend build-api test-api prod-api
.PHONY: build-backend package package-frontend package-api package-backend

help:
	@printf '%s\n' \
		'make install           安装前端依赖并下载 Go 模块' \
		'make db-init           初始化 MySQL 表和管理员账号，默认 ENV=test' \
		'make dev               启动本地开发服务，只读 configs/test.yml' \
		'make preview           构建并预览前端发布产物，默认 ENV=test' \
		'                       db-init 和 preview 可用 ENV=prod 显式选择生产配置' \
		'make check             运行自动化测试' \
		'make build             编译本机版本到 build/，只复制 test.yml' \
		'make test              编译 Linux 测试版到 build/，只复制 test.yml' \
		'make prod              编译 Linux 生产版到 build/，只复制 prod.yml' \
		'                       test 和 prod 默认 amd64，可指定 GOARCH=arm64' \
		'make build-frontend    只构建前端到 build/frontend/' \
		'make build-api         编译本机后端并复制 test.yml' \
		'make test-api          编译 Linux 测试后端并复制 test.yml' \
		'make prod-api          编译 Linux 后端并复制 prod.yml'

install:
	npm ci --include=dev --no-audit --no-fund
	go mod download

db-init:
	go run ./api/cmd/toread -env "$(ENV)" -init-db

dev: $(filter build,$(MAKECMDGOALS))
	ENV=test npm run dev

preview: build-frontend
	ENV="$(ENV)" npm run preview

check:
	go test ./api/...

build: build-api build-frontend

test: test-api build-frontend

prod: prod-api build-frontend

build-frontend:
	NODE_ENV=production npm run build

test-api prod-api: export TOREAD_GOARCH = $(GOARCH)
build-api test-api prod-api:
	@set -eu; \
		profile=test; \
		if [ "$@" = build-api ]; then \
			os=$$(go env GOHOSTOS); arch=$$(go env GOHOSTARCH); \
		else \
			if [ "$@" = prod-api ]; then profile=prod; fi; \
			os=linux; arch="$$TOREAD_GOARCH"; \
			case "$$arch" in amd64|arm64) ;; *) printf '%s\n' 'GOARCH 仅支持 amd64 或 arm64' >&2; exit 1 ;; esac; \
		fi; \
		config="configs/$$profile.yml"; \
		if [ ! -f "$$config" ]; then \
			printf '缺少 %s，请从 configs/%s.example.yml 创建并填写配置。\n' "$$config" "$$profile" >&2; exit 1; \
		fi; \
		mkdir -p build/configs; \
		chmod 0700 build/configs; \
		stage=$$(mktemp -d build/.api.XXXXXX); \
		trap 'for f in "$$stage/toread" "$$stage/config.yml"; do if [ -f "$$f" ]; then unlink "$$f"; fi; done; rmdir "$$stage"' 0; \
		trap 'exit 1' 1 2 3 15; \
		install -m 0600 "$$config" "$$stage/config.yml"; \
		CGO_ENABLED=0 GOOS="$$os" GOARCH="$$arch" go build -trimpath -buildvcs=false -o "$$stage/toread" ./api/cmd/toread; \
		for f in build/configs/test.yml build/configs/prod.yml build/configs/*.example.yml; do \
			if [ "$$f" != "build/$$config" ] && [ -f "$$f" ]; then unlink "$$f"; fi; \
		done; \
		mv -f "$$stage/config.yml" "build/$$config"; \
		mv -f "$$stage/toread" build/toread; \
		printf '已生成 build/toread (%s/%s) 和 build/%s\n' "$$os" "$$arch" "$$config"

# 兼容旧命令，统一输出到 build/。
build-backend: build-api
package: prod
package-frontend: build-frontend
package-api package-backend: prod-api
