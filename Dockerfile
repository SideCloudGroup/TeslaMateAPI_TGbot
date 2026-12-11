# 构建阶段（在宿主机原生架构上交叉编译，修复多架构二进制并跳过 QEMU 模拟编译）
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH

# 安装构建依赖
RUN apk add --no-cache git ca-certificates tzdata

# 设置工作目录
WORKDIR /build

# 复制go模块文件
COPY go.mod go.sum ./

# 下载依赖
RUN go mod download

# 复制源代码
COPY . .

# 编译应用
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-w -s" -o teslamate-bot ./cmd/teslamate-bot

# 运行阶段
FROM alpine:latest

# 安装运行时依赖（含 Noto CJK 中文字体，用于纯 Go 无浏览器报表出图）
RUN apk --no-cache add ca-certificates tzdata font-noto-cjk

# 创建非root用户
RUN addgroup -g 1000 appuser && \
    adduser -D -u 1000 -G appuser appuser

# 设置工作目录
WORKDIR /app

# 从构建阶段复制二进制文件
COPY --from=builder /build/teslamate-bot /app/

# 设置时区环境变量（可通过docker run -e覆盖）
ENV TZ=Asia/Shanghai

# 切换到非root用户
USER appuser

# 启动应用
CMD ["/app/teslamate-bot", "-config", "/app/config.toml"]
