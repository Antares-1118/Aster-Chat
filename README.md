# Ai-Assistant

# keywords-filter环境搭建

1.下载protoc编译器
```
https://github.com/protocolbuffers/protobuf/releases?page=11#release-v22.0
下载并解压完成后, 添加bin文件夹到用户环境变量的Path
```
2.protoc插件安装以支持go语言
```
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.28                           #用于支持编译message
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.2                           #用于支持编译service
```
3.编译.proto文件
```
protoc.exe --go_out=. --go_opt paths=source_relative .\proto\filter.proto               #编译message, --go_out= 控制输出目录, --go_opt 控制生成文件的路径格式
protoc.exe --go-grpc_out=. --go-grpc_opt paths=source_relative .\proto\filter.proto     #编译service
go mod tidy                                                                             #对齐依赖
```
4.引入sensitive敏感词探测模块(基于go语言开发)
```
go get github.com/importcjj/sensitive
```
5.引入日志模块
```
go get github.com/sirupsen/logrus
```

# keywords-filter服务启动方法
```
1.初始化敏感词字典
go run .\filter-server\main.go --format --dict <dict path> #--dict指定字典位置,默认使用\filter\dict.txt

2.启动服务
go run .\filter-server\main.go  --config <config> --dict <dict path> #--config指定配置文件位置,默认\filter\dev.config.yaml
```

# ai-chat-service环境搭建
1.编译.proto文件
```
protoc.exe --go_out=. --go_opt paths=source_relative .\proto\chat.proto               #编译message
protoc.exe --go-grpc_out=. --go-grpc_opt paths=source_relative .\proto\chat.proto     #编译service
go mod tidy                                                                             #对齐依赖
```

# 如何实现一个grpc服务
以FilterService为例:
1. 定义协议：在 .proto 中声明 Filter 服务和请求、响应。
2. 生成代码：生成 proto.FilterServer 接口等 Go 代码。
3. 写过滤功能：定义 filter.IFilter，并实现敏感词过滤。
4. 定义服务结构体：filterService 持有一个 filter.IFilter 字段。
5. 实现服务方法：为 *filterService 实现 Validate、FindAll 等接口要求的方法。
6. 写 NewFilterService：接收过滤实例，创建结构体，以 proto.FilterServer 类型返回。
7. 在 main 中组装：初始化过滤器 → 调用 NewFilterService → 注册到 gRPC


# 开源chat后端
1.下载后端代码
```
git clone https://github.com/Arvintian/chatgpt-web.git
```

# web前端
编译
```
cd ai-chat-web
pnpm bootstrap
pnpm run build-only #打包构建
```

# tokenizer
1.镜像构建
```
sudo docker build -t 192.168.175.130:5000/2404/tokenizer:1.0.0 .
```
2.服务启动
```
docker service create --name 2404-tokenizer \
-p 3002:3002 --replicas 2 \
--with-registry-auth \
192.168.175.130:5000/2404/tokenizer:1.0.0
```