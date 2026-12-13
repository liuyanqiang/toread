.DEFAULT_GOAL := help

GOARCH ?= amd64
export GOTELEMETRY := off

.PHONY: help install db-init dev preview build build-frontend build-backend package package-frontend package-backend

help:
	@printf '%s\n' \
		'make install           安装前端依赖并下载 Go 模块' \
		'make db-init           初始化 MySQL 表和管理员账号' \
		'make dev               启动前端和 Go API' \
		'make preview           构建并预览前端发布产物' \
		'make build             构建前端和本机 Go 后端' \
		'make build-frontend    构建到 frontend/dist/' \
		'make build-backend     构建本机二进制 build/admin-console' \
		'make package           生成前端和后端发布包' \
		'make package-frontend  生成前端发布包' \
		'make package-backend   生成 Linux 后端包，GOARCH 默认 amd64，可设为 arm64'

install:
	npm ci --include=dev --no-audit --no-fund
	go mod download

db-init:
	go run ./backend -init-db

dev:
	npm run dev

preview: build-frontend
	npm run preview

build: build-frontend build-backend

build-frontend:
	npm run build

build-backend:
	@set -eu; \
		mkdir -p build; \
		temporary=$$(mktemp build/.admin-console.XXXXXX); \
		trap 'rm -f "$$temporary"' 0; \
		trap 'exit 1' 1 2 3 15; \
		host_os=$$(go env GOHOSTOS); \
		host_arch=$$(go env GOHOSTARCH); \
		CGO_ENABLED=0 GOOS="$$host_os" GOARCH="$$host_arch" go build -trimpath -buildvcs=false -o "$$temporary" ./backend; \
		chmod 755 "$$temporary"; \
		mv -f "$$temporary" build/admin-console

package: package-frontend package-backend

release:
	mkdir -p "$@"

package-frontend: | release
	@set -eu; \
		version=$$(node -p 'require("./package.json").version'); \
		case "$$version" in ''|*[!0-9A-Za-z.+-]*) printf '%s\n' 'package.json 的版本号无效' >&2; exit 1 ;; esac; \
		archive="release/admin-console-frontend-$$version.tar.gz"; \
		staging=$$(mktemp -d "$$PWD/release/.frontend.XXXXXX"); \
		trap 'rm -rf "$$staging"' 0; \
		trap 'exit 1' 1 2 3 15; \
		npm run build -- --outDir "$$staging/dist" --emptyOutDir; \
		COPYFILE_DISABLE=1 tar -czf "$$staging/frontend.tar.gz" -C "$$staging/dist" index.html assets; \
		chmod 644 "$$staging/frontend.tar.gz"; \
		mv -f "$$staging/frontend.tar.gz" "$$archive"; \
		printf '已生成 %s\n' "$$archive"

package-backend: export ADMIN_RELEASE_GOARCH = $(GOARCH)
package-backend: | release
	@set -eu; \
		arch="$$ADMIN_RELEASE_GOARCH"; \
		case "$$arch" in amd64|arm64) ;; *) printf '%s\n' 'GOARCH 必须为 amd64 或 arm64' >&2; exit 1 ;; esac; \
		version=$$(node -p 'require("./package.json").version'); \
		case "$$version" in ''|*[!0-9A-Za-z.+-]*) printf '%s\n' 'package.json 的版本号无效' >&2; exit 1 ;; esac; \
		archive="release/admin-console-backend-$$version-linux-$$arch.tar.gz"; \
		staging=$$(mktemp -d "$$PWD/release/.backend.XXXXXX"); \
		trap 'rm -rf "$$staging"' 0; \
		trap 'exit 1' 1 2 3 15; \
		CGO_ENABLED=0 GOOS=linux GOARCH="$$arch" go build -trimpath -buildvcs=false -o "$$staging/admin-console" ./backend; \
		chmod 755 "$$staging/admin-console"; \
		COPYFILE_DISABLE=1 tar -czf "$$staging/backend.tar.gz" -C "$$staging" admin-console -C "$$PWD" \
			database/schema.sql database/migrations database/README.md deploy/nginx.conf deploy/admin-console.service DEPLOYMENT.md; \
		chmod 644 "$$staging/backend.tar.gz"; \
		mv -f "$$staging/backend.tar.gz" "$$archive"; \
		printf '已生成 %s\n' "$$archive"
