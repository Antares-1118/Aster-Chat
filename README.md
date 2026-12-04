# Ai-Assistant

## 服务功能概览

| 服务 / 目录 | 主要功能 |
| --- | --- |
| `ai-chat-web` | 聊天前端，提供会话管理、流式回答展示、Markdown / 代码渲染和聊天参数设置。 |
| `ai-chat-backend` | 面向浏览器的 HTTP 后端，提供聊天、配置、会话及健康检查接口，通过 gRPC 调用聊天服务。 |
| `ai-chat-service` | 核心聊天业务服务，通过 gRPC 提供普通和流式聊天；组织上下文、控制 Token 用量、调用模型接口，并协调敏感词检查、关键词匹配、历史回答检索及聊天记录存储。 |
| `keywords-filter` | 基于词典提供 gRPC 文本校验和关键词查找。部署时分为 `keywords`（匹配业务关键词）和 `sensitive`（检测敏感词）两个服务，使用不同词典。 |
| `tokenizer` | 基于 Python 和 tiktoken 提供 HTTP 接口，估算消息的 Token 数量，供聊天服务控制上下文长度和请求预算。 |
| `openai-api-proxy` | 模型 API 中转服务，将 `/v1/*` 请求转发到配置的上游；验证访问令牌、随机选择上游 API Key，并通过令牌桶限流（每实例每秒 10 个令牌，桶容量 10）。 |
| `mock-openai-api` | 模拟 OpenAI 聊天接口，从预设文本中随机返回普通或流式响应，用于本地联调和测试，无需调用真实模型。 |
| `ai-chat-stack` | 统一部署目录，包含 Docker Swarm Compose 配置和服务配置，管理服务副本、健康检查及滚动更新。 |

主要调用链：`ai-chat-web → ai-chat-backend → ai-chat-service → 模型 API`。模型 API 可通过 `openai-api-proxy` 中转，测试可替换为 `mock-openai-api`；聊天服务还会调用 `keywords`、`sensitive` 和 `tokenizer`。

配套基础设施：**Kvstore** 缓存会话上下文，**MySQL** 存储聊天记录，**向量数据库** 根据关键词检索历史记录，**Registry** 存放部署用 Docker 镜像。

# 服务部署
OpenAI 接口模拟服务和代理服务不依赖项目内部的Redis、MySQL等基础设施, 可单独部署, 其他服务耦合性强, 可以将其打包成docker镜像后, 推送至注册中心, 务通过 ai-chat-stack/compose.yaml 统一部署

## OpenAI 接口模拟服务
1.docker镜像构建
```
cd mock-openai-api
docker build -t chat/mock-openai-api:1.0.0 .
```
2.启动镜像服务
```
docker run -d -p 8083:8083 --name chat-mock-openai-api chat/mock-openai-api:1.0.0
```
## 代理服务
1.docker镜像构建
```
cd openai-api-proxy
docker build -t chat/openai-api-proxy:1.0.0 .
```
2.启动镜像服务
```
docker run -d -p 8084:8084 --name chat-openai-api-proxy chat/openai-api-proxy:1.0.0
```
3. 停止服务
```
docker stop openai-api-proxy
docker rm openai-api-proxy
```
## 注册中心
1.docker镜像拉取
```
docker pull swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/registry:2
docker tag swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/registry:2 registry:2
```
2.启动注册中心
```
docker run -d -p 5000:5000 --restart=always --name registry \
-v /data/registry:/var/lib/registry \
registry:2
```
## mysql
1.启动mysql
```
sudo systemctl start mysql
```
2.登录
```
mysql -u root -p
```
3.建表
```
source /PATH/create_db.sql;
```
4.查询
```
DROP DATABASE ai_chat           #删除已有的库(如果有必要)
USE ai_chat                     #切换数据库到ai_chat
SELECT * FROM chat_records;     #打印表中数据
```

## kvstore缓存服务
1. 克隆代码
```
git clone http://gitlab.0voice.com/hanjinzhi/kvstore.git
```
2. 编译
```
cd kvstore 
make
```
3. 修改配置文件
```
#config/config.ini

[replication]
master_host = 192.168.175.130 #修改为部署所在机器的ip地址

[persistence_mode]
;持久化方式, RDB=全量持久化, AOF=增量持久化
PERSISTENCE_MODE = RDB        #修改持久化方式
```
4. 启动服务
```
cd kvstore
./kvstore
```
## 构建核心服务docker镜像并推送至私有仓库
```
cd tokenizer
docker build -t 192.168.175.130:5000/chat/tokenizer:1.0.0 .
docker push 192.168.175.130:5000/chat/tokenizer:1.0.0

cd keywords-filter
docker build -t 192.168.175.130:5000/chat/keywords-filter:1.0.0 .
docker push 192.168.175.130:5000/chat/keywords-filter:1.0.0

cd ai-chat-service
docker build -t 192.168.175.130:5000/chat/ai-chat-service:1.0.0 .
docker push 192.168.175.130:5000/chat/ai-chat-service:1.0.0

cd ai-chat-backend
docker build -t 192.168.175.130:5000/chat/ai-chat-backend:1.0.0 .
docker push 192.168.175.130:5000/chatai-chat-backend:1.0.0
```
## 使用compose.yaml一次性部署服务
```
cd ai-chat-stack
docker stack deploy -c  compose.yaml ai-chat-stack  #部署服务
docker stack rm ai-chat-stack                       #移除服务
```












<details>
<summary>开发时环境搭建</summary>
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
</details>