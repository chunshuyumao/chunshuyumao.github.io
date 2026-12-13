BIN     := blog
GOFLAGS := -ldflags="-s -w"
CONFIG  := config.yaml
GO_SRCS := $(wildcard *.go)

.PHONY: all bin build preview deploy deploy-fast clean rebuild help

all: build

## 编译二进制（仅源码变动时重编）
bin: $(GO_SRCS) go.mod go.sum
	go build $(GOFLAGS) -o $(BIN) .

## 编译 + 构建站点（生成 public/）
build: bin
	./$(BIN) build -config $(CONFIG)

## 编译 + 构建 + 预览（内容变了要重新生成时用）
preview: bin
	./$(BIN) build -serve -config $(CONFIG)

## 只起服务器，不重新生成（public/ 已存在时用）
serve: bin
	./$(BIN) serve -config $(CONFIG)

## 编译 + 构建 + 发布
deploy: bin
	./$(BIN) deploy -config $(CONFIG)

## 只推现有 public/，不重新构建
deploy-fast: bin
	./$(BIN) deploy -skip-build -config $(CONFIG)

## 清空输出目录
clean: bin
	./$(BIN) clean -config $(CONFIG)

## 强制重编译
rebuild:
	rm -f $(BIN)
	$(MAKE) bin

help:
	@echo "make bin          编译二进制"
	@echo "make build        编译 + 构建站点"
	@echo "make preview      编译 + 构建 + 本地预览"
	@echo "make serve        只起服务器，不重新生成"
	@echo "make deploy       编译 + 构建 + 发布"
	@echo "make deploy-fast  只推现有 public/"
	@echo "make clean        清空 public/"
	@echo "make rebuild      强制重编译"
