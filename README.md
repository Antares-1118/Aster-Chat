# AI Assistant

面向技术学习场景的 AI 问答助手，采用 Vue 3 前端、Go HTTP / gRPC 服务与独立 Python 文本处理服务。支持流式回答、会话上下文、敏感词检测、关键词归一化，以及基于历史问答的向量检索和答案复用。

## 服务功能概览

| 服务 / 目录 | 主要功能 |
| --- | --- |
| `ai-chat-web` | 聊天前端，提供会话管理、流式回答、Markdown / 代码渲染和聊天参数设置；展示回答来源、单次 Token 消耗、缓存节省量及当前会话累计消耗。 |
| `ai-chat-backend` | 面向浏览器的 HTTP 后端，通过 gRPC 调用聊天服务，将流式回答、回答来源和 Token 统计传给前端，并提供配置和健康检查等接口。 |
| `ai-chat-service` | 核心 gRPC 聊天服务，支持普通及流式回答；执行敏感词检查、组织上下文、控制 Token 预算，先检索历史问答缓存，未命中时调用模型，并保存上下文、问答及问题向量。 |
| `embedding` | 基于 FastAPI 和 BGE 模型的独立向量生成服务；`POST /embed` 接收文本并返回向量，存储和检索由 kvstore 负责。 |
| `answer-judge` | 基于 Python 的本地缓存问题等价性判定服务；`POST /judge` 接收当前问题和 1～3 条候选问答，通过 OpenAI 兼容模型接口逐条比较当前问题与缓存问题，仅在两者要求同一份答案时返回首个匹配候选的 `selected_id`，无匹配时返回 `null`；判定不使用缓存答案。 |
| `kestrel` | 提供高速内存 KV 缓存, 支持持久化，供聊天服务保存会话上下文及“问题原文 → 回答”缓存；与向量检索配合复用历史答案。 |
| `filter` | 基于词典提供 gRPC 文本校验和关键词查找；当前 Stack 部署为 `sensitive`，用于聊天前的敏感词检查，未单独部署 `keywords` 服务。 |
| `tokenizer` | 基于 Python 和 tiktoken 提供 HTTP Token 估算接口，用于上下文预算、回答消耗和缓存节省量统计；支持当前配置的 `deepseek-flash`，统计为本地估算值。 |
| `openai-api-proxy` | 模型 API 中转服务，转发 `/v1/*` 请求，验证访问令牌、随机选择上游 API Key，并按每实例每秒 10 个令牌、桶容量 10 限流；对 DeepSeek 官方上游的聊天请求加入 `thinking.type=disabled`，关闭思考模式。 |
| `mock-openai-api` | 模拟 OpenAI 聊天接口，从预设文本中随机返回普通或流式响应，用于本地联调，无需调用真实模型。 |
| `ai-chat-stack` | Docker Swarm 统一部署目录，包含服务配置、副本数、健康检查、滚动更新和向量数据挂载；当前各服务的重启策略为 `condition: none`。 |

主要调用链：`ai-chat-web → ai-chat-backend → ai-chat-service`。聊天服务通过 `sensitive` 检查输入、`keywords` 提取并归一化关键词，再调用 `embedding` 生成向量，通过 gRPC 网关查询 `kestrel`，读取最多 3 条有效候选问答；随后调用 `answer-judge → OpenAI 兼容模型接口`，逐条判定当前问题与缓存问题是否等价，命中时复用对应的历史答案，无匹配时调用大模型生成回答。未配置 `answer-judge` 或判定服务调用失败时，回退到关键词向量相似度规则，仅在相似度大于 0.99 且候选问答有效时复用，否则调用大模型。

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

#建议使用代理加载依赖
cd embedding
docker build --network=host \
    --build-arg HTTP_PROXY=http://x.x.x.x:x \
    --build-arg HTTPS_PROXY=http://x.x.x.x:x \
    -t 192.168.175.130:5000/chat/embedding:1.0.0 .
docker push 192.168.175.130:5000/chat/embedding:1.0.0

cd keywords
docker build  --network=host \
    --build-arg HTTP_PROXY=http://x.x.x.x:x \
    --build-arg HTTPS_PROXY=http://x.x.x.x:x \
    -t 192.168.175.130:5000/chat/keywords:1.0.0 .
docker push 192.168.175.130:5000/chat/keywords:1.0.0

```
### 开发环境使用compose.yaml一次性部署服务
```
cd ai-chat-stack
docker stack deploy -c compose.yaml ai-chat-stack                                               #部署服务
docker stack rm ai-chat-stack                                                                   #移除服务
docker service update --image 192.168.175.130:5000/chat/service --force ai-chat-stack_service   #更新服务
python3 answer-judge/server.py \                                                                #启动answer-judge服务
    --host 0.0.0.0 \
    --port 8002 \
    --model-url http://127.0.0.1:8000/v1 \
    --model Qwen/Qwen3.5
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
docker stack deploy -c compose.prod.yaml ai-chat-stack                #启动Aster Chat服务
python3 answer-judge/server.py \                                      #启动answer-judge服务
    --host 0.0.0.0 \
    --port 8002 \
    --model-url http://127.0.0.1:8000/v1 \
    --model Qwen/Qwen3.5
```
