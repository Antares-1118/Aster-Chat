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
protoc.exe --go_out=. --go_opt paths=source_relative .\proto\filter.proto               #编译message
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