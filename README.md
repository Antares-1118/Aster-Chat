# Aster Chat

Aster Chat 是一套面向生产部署的智能对话平台，提供从 Web 聊天、上下文管理到模型调用、语义检索和数据缓存的完整链路。项目采用前后端分离与微服务架构，支持普通及流式对话、Markdown 与代码渲染、会话管理、敏感词检测、Token 用量统计，以及基于向量相似度的历史问答复用。

系统由聊天前端、HTTP 后端、gRPC 聊天服务、Embedding 向量服务、KV 缓存、关键词过滤、Tokenizer 和模型 API 代理等组件组成，并提供 Docker 镜像构建与 Docker Swarm 集群部署配置。通过缓存和语义检索减少重复模型调用，在保留对话体验的同时降低延迟与模型成本；同时支持 Mock API，便于本地开发和联调。

主要调用链为：`ai-chat-web → ai-chat-backend → ai-chat-service`。聊天服务会先完成输入校验、上下文组织和历史问答检索；命中相似问答时直接复用结果，未命中时调用上游大模型，并保存会话上下文、问答记录及问题向量。

## 服务功能概览

| 服务 / 目录 | 主要功能 |
| --- | --- |
| `ai-chat-web` | 聊天前端，提供会话管理、流式回答、Markdown / 代码渲染和聊天参数设置；展示回答来源、单次 Token 消耗、缓存节省量及当前会话累计消耗。 |
| `ai-chat-backend` | 面向浏览器的 HTTP 后端，通过 gRPC 调用聊天服务，将流式回答、回答来源和 Token 统计传给前端，并提供配置和健康检查等接口。 |
| `ai-chat-service` | 核心 gRPC 聊天服务，支持普通及流式回答；执行敏感词检查、组织上下文、控制 Token 预算，先检索历史问答缓存，未命中时调用模型，并保存上下文、问答及问题向量。 |
| `embedding` | 基于 FastAPI 和 BGE 模型的独立向量生成服务；`POST /embed` 接收文本并返回向量，存储和检索由 kvstore 负责。 |
| `kvstore` | 提供高速内存 KV 缓存, 支持持久化，供聊天服务保存会话上下文及“问题原文 → 回答”缓存；与向量检索配合复用历史答案。 |
| `keywords-filter` | 基于词典提供 gRPC 文本校验和关键词查找；当前 Stack 部署为 `sensitive`，用于聊天前的敏感词检查，未单独部署 `keywords` 服务。 |
| `tokenizer` | 基于 Python 和 tiktoken 提供 HTTP Token 估算接口，用于上下文预算、回答消耗和缓存节省量统计；支持当前配置的 `deepseek-flash`，统计为本地估算值。 |
| `openai-api-proxy` | 模型 API 中转服务，转发 `/v1/*` 请求，验证访问令牌、随机选择上游 API Key，并按每实例每秒 10 个令牌、桶容量 10 限流；对 DeepSeek 官方上游的聊天请求加入 `thinking.type=disabled`，关闭思考模式。 |
| `mock-openai-api` | 模拟 OpenAI 聊天接口，从预设文本中随机返回普通或流式响应，用于本地联调，无需调用真实模型。 |
| `ai-chat-stack` | Docker Swarm 统一部署目录，包含服务配置、副本数、健康检查、滚动更新和向量数据挂载；当前各服务的重启策略为 `condition: none`。 |

主要调用链：`ai-chat-web → ai-chat-backend → ai-chat-service`。聊天服务通过 `sensitive` 检查输入、`keywords` 提取关键词，再调用 `embedding` 生成向量，通过 gRPC 网关查询 kvstore；相似度大于 0.99 且问答记录存在时复用历史回答，否则调用大模型。

存储分工：`embedding` 只生成向量；问答 JSON、会话上下文和向量索引均保存在 kvstore。模型文件随 embedding 镜像部署。

Token 统计：流式回答返回本次消耗和缓存节省量；缓存命中时模型消耗为 0。前端按路由中的会话 `uuid` 汇总该会话当前保留的 AI 回复，删除、清空或重新生成回复会改变累计值；该统计不是模型供应商的实际账单。

配套基础设施：**Registry** 存放部署镜像。

## 服务部署
将各服务打包成docker镜像后, 推送至注册中心, 通过 ai-chat-stack/compose.yaml 统一部署

### 注册中心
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

### 构建核心服务docker镜像并推送至注册中心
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
docker push 192.168.175.130:5000/chat/ai-chat-backend:1.0.0

cd openai-api-proxy
docker build -t 192.168.175.130:5000/chat/openai-api-proxy:1.0.0 .
docker push 192.168.175.130:5000/chat/openai-api-proxy:1.0.0

cd kvstore
docker build -t 192.168.175.130:5000/chat/kvstore:1.0.0 .
docker push 192.168.175.130:5000/chat/kvstore:1.0.0

cd kvstore/gateway
docker build -t 192.168.175.130:5000/chat/kvstore-gateway:1.0.0 .
docker push 192.168.175.130:5000/chat/kvstore-gateway:1.0.0

cd embedding
docker build --network=host \
    --build-arg HTTP_PROXY=http://192.168.175.1:10809 \
    --build-arg HTTPS_PROXY=http://192.168.175.1:10809 \
    -t 192.168.175.130:5000/chat/embedding:1.0.0 .
docker push 192.168.175.130:5000/chat/embedding:1.0.0

cd keywords
docker build  --network=host \
    --build-arg HTTP_PROXY=http://192.168.175.1:10809 \
    --build-arg HTTPS_PROXY=http://192.168.175.1:10809 \
    -t 192.168.175.130:5000/chat/keywords:1.0.0 .
docker push 192.168.175.130:5000/chat/keywords:1.0.0

```
### 开发环境使用compose.yaml一次性部署服务
```
cd ai-chat-stack
docker stack deploy -c compose.yaml ai-chat-stack                                               #部署服务
docker stack rm ai-chat-stack                                                                   #移除服务
docker service update --image 192.168.175.130:5000/chat/service --force ai-chat-stack_service   #更新服务
```
### 生产环境部署
1. 把项目整个 ai-chat-stack/ 目录复制到生产机

2. 在 /etc/docker/daemon.json 中合并以下字段，保留已有字段：
```
{
  "insecure-registries": ["192.168.175.130:5000"]
}
```
执行:
```
sudo systemctl restart docker
curl -fsS http://192.168.175.130:5000/v2/
```
3. 初始化并核对配置
尚未加入 Swarm 时执行：
docker swarm init --advertise-addr <生产机IP>
docker node ls

修改 compose.prod.yaml：
  - 所有镜像标签改为已成功推送的版本；CI 产物使用完整提交 SHA。
  - node.hostname 约束改为实际生产节点名。
  - 核对 configs/prod/ 中的模型 API Key、上游地址和服务间访问令牌。

4. 一次性启动
```
cd ai-chat-stack
docker stack config -c compose.prod.yaml > /dev/null &&
docker stack deploy -c compose.prod.yaml ai-chat-stack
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



<details>
<summary>CI/CD</summary>
1.runer安装预注册
```
下载存储库配置脚本并运行
curl -L "https://packages.gitlab.com/install/repositories/runner/gitlab-runner/script.deb.sh" -o script.deb.sh
sudo bash script.deb.sh
```
```
安装runner
sudo apt install gitlab-runner
```
```
注册runner
sudo gitlab-runner register
```
</details>
