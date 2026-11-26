# 编译阶段
FROM quay.io/0voice/golang:1.20 as stage0
WORKDIR /src/ai-chat-service
RUN go env -w GOPROXY=https://goproxy.cn,https://proxy.golang.com.cn,direct
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o ai-chat-service ./chat-server

FROM quay.io/0voice/alpine:3.18 as stage1
# RUN apk update && apk add curl
ADD ./grpc_health_probe-linux-amd64 /usr/bin/grpc_health_probe
RUN chmod +x /usr/bin/grpc_health_probe
MAINTAINER nick
WORKDIR /app/
ADD ./dev.config.yaml /app/config.yaml
COPY --from=stage0 /src/ai-chat-service/ai-chat-service ./
# 指定入口程序
ENTRYPOINT ["./ai-chat-service"]
# 指定容器的启动命令或者入口程序的参数
CMD ["--config=config.yaml"]
