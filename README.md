# Ai-Assistant

## 服务功能概览

| 服务 / 目录 | 主要功能 |
| --- | --- |
| `ai-chat-web` | 聊天前端，提供会话管理、流式回答、Markdown / 代码渲染和聊天参数设置；展示回答来源、单次 Token 消耗、缓存节省量及当前会话累计消耗。 |
| `ai-chat-backend` | 面向浏览器的 HTTP 后端，通过 gRPC 调用聊天服务，将流式回答、回答来源和 Token 统计传给前端，并提供配置和健康检查等接口。 |
| `ai-chat-service` | 核心 gRPC 聊天服务，支持普通及流式回答；执行敏感词检查、组织上下文、控制 Token 预算，先检索历史问答缓存，未命中时调用模型，并保存上下文、问答及问题向量。 |
| `embedding` | 基于 FastAPI 和 BGE 模型的独立向量生成服务；`POST /embed` 接收文本并返回向量，存储和检索由 kvstore 负责。 |
| `kvstore` | 提供兼容 Redis 协议的 KV 存储，供聊天服务保存会话上下文及“问题原文 → 回答”缓存；与向量检索配合复用历史答案。 |
| `keywords-filter` | 基于词典提供 gRPC 文本校验和关键词查找；当前 Stack 部署为 `sensitive`，用于聊天前的敏感词检查，另有独立的 `keywords` 服务负责关键词提取。 |
| `tokenizer` | 基于 Python 和 tiktoken 提供 HTTP Token 估算接口，用于上下文预算、回答消耗和缓存节省量统计；支持当前配置的 `deepseek-flash`，统计为本地估算值。 |
| `openai-api-proxy` | 模型 API 中转服务，转发 `/v1/*` 请求，验证访问令牌、随机选择上游 API Key，并按每实例每秒 10 个令牌、桶容量 10 限流；对 DeepSeek 官方上游的聊天请求加入 `thinking.type=disabled`，关闭思考模式。 |
| `mock-openai-api` | 模拟 OpenAI 聊天接口，从预设文本中随机返回普通或流式响应，用于本地联调，无需调用真实模型。 |
| `ai-chat-stack` | Docker Swarm 统一部署目录，包含服务配置、副本数、健康检查、滚动更新和向量数据挂载；`kvstore-gateway` 显式设置失败重启，其他服务使用默认重启策略。 |

主要调用链：`ai-chat-web → ai-chat-backend → ai-chat-service`。聊天服务通过 `sensitive` 检查输入、`keywords` 提取关键词，再调用 `embedding` 生成向量，通过 gRPC 网关查询 kvstore；相似度大于 0.99 且问答记录存在时复用历史回答，否则调用大模型。

存储分工：`embedding` 只生成向量；问答 JSON、会话上下文和向量索引均保存在 kvstore。模型文件随 embedding 镜像部署。

Token 统计：流式回答返回本次消耗和缓存节省量；缓存命中时模型消耗为 0。前端按路由中的会话 `uuid` 汇总该会话当前保留的 AI 回复，删除、清空或重新生成回复会改变累计值；该统计不是模型供应商的实际账单。

配套基础设施：**Registry** 存放部署镜像；项目保留 **MySQL** 初始化和聊天记录数据层，但当前聊天处理流程未调用该数据层写入聊天记录。

# 服务部署
OpenAI 接口模拟服务和代理服务不依赖项目内部的Redis、MySQL等基础设施, 可单独部署, 其他服务耦合性强, 可以将其打包成docker镜像后, 推送至注册中心, 服务通过 ai-chat-stack/compose.yaml 统一部署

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

### 配置 HTTP 仓库访问

本文使用 `192.168.175.130:5000`，请按实际地址统一修改 CI、BuildKit 和 Compose 配置。在执行推送的主机及所有 Swarm 节点上，将以下字段合并到 `/etc/docker/daemon.json`（保留已有配置），再重启 Docker 使其生效：

```json
{
  "insecure-registries": ["192.168.175.130:5000"]
}
```

```bash
sudo systemctl restart docker
docker info
curl -fsS http://192.168.175.130:5000/v2/
```

## 构建核心服务docker镜像并推送至私有仓库

手动构建与 CI 是两种构建入口。以下命令均从仓库根目录执行，需要 Docker、Node.js 22 和与 CI 一致的 pnpm 12.26.0。

先构建前端并复制到后端构建上下文；Stack 通过后端提供页面，无需另行部署前端镜像。`www` 是生成产物，下面会替换其内容：

```bash
set -e
npm install --global pnpm@12.26.0
(cd ai-chat-web && pnpm install --frozen-lockfile && pnpm run build-only)
test -f ai-chat-web/dist/index.html
rm -rf ai-chat-backend/www
mkdir -p ai-chat-backend/www
cp -a ai-chat-web/dist/. ai-chat-backend/www/
```

确认 `embedding/models/bge-small-zh-v1.5` 包含完整模型权重、配置和分词器文件，详见 [embedding 说明](embedding/README.md)。运行时为离线模式，缺少模型不能靠启动时下载补齐。

```bash
set -e
for service in tokenizer keywords-filter ai-chat-service ai-chat-backend openai-api-proxy kvstore kvstore-gateway embedding keywords; do
  context="./$service"
  if [ "$service" = "kvstore-gateway" ]; then
    context=./kvstore/gateway
  fi
  image="192.168.175.130:5000/chat/$service:1.0.0"
  docker build -t "$image" "$context"
  docker push "$image"
done
```

如构建环境需代理，在对应 `docker build` 命令中添加 `--build-arg HTTP_PROXY=http://<代理地址>:<端口> --build-arg HTTPS_PROXY=http://<代理地址>:<端口>`，按网络需要添加 `--network=host`。代理地址须从构建容器可达。CI 当前未配置这些代理参数。

## 使用 Compose 文件部署到 Swarm

部署前完成以下准备：

- 在管理节点执行 `docker info` 确认 Swarm 状态；新集群先运行 `docker swarm init --advertise-addr <管理节点IP>`，其他节点使用其输出的加入命令。
- 选择 `ai-chat-stack/compose.yaml`（`configs/`）或 `compose.prod.yaml`（`configs/prod/`）。核对配置中的模型上游地址、API Key，以及服务间匹配的访问令牌。
- 用 `docker node ls` 检查节点名。普通配置将 embedding、kvstore 固定到 `ubuntu`，生产配置固定到 `hjz`；部署前改为实际节点名，否则任务无法调度。kvstore 数据使用节点本地卷，迁移节点时需同步迁移数据。
- 确认全部 9 个镜像标签已推送。手动构建使用 `1.0.0`，CI 使用完整提交 SHA；当前生产文件还混用了固定 SHA 和 `1.0.0`，不会自动选择最新 CI 镜像。部署 CI 产物时，将所选 Compose 中各 `image` 标签改为成功流水线的完整 SHA（`sensitive` 对应 `chat/keywords-filter`）。

从仓库根目录进入部署目录，在 Swarm 管理节点执行：

```bash
cd ai-chat-stack
# 普通环境；生产环境将文件名替换为 compose.prod.yaml
docker stack deploy -c compose.yaml ai-chat-stack
docker stack services ai-chat-stack
docker stack ps --no-trunc ai-chat-stack
curl -fsS http://127.0.0.1:7080/api/health
```

页面入口为 `http://<Swarm节点IP>:7080`。更新时先修改所选 Compose 中的镜像标签，再执行同一条部署命令。仅临时更新单个服务的示例（将标签替换为已推送版本，随后同步修改 Compose，避免下次部署覆盖）：

```bash
docker service update --image 192.168.175.130:5000/chat/ai-chat-service:1.0.0 --force ai-chat-stack_ai-chat-service
```

修改 `configs` 文件内容时，需要同时更换 Compose 中对应的配置资源名及服务的 `source` 引用，再重新部署，因为 Swarm config 内容不可原地更新。需要移除服务时单独执行 `docker stack rm ai-chat-stack`；该操作不会删除持久化数据卷。


<details>
<summary>CI/CD</summary>

### 1. 首次运行前：将 BuildKit 镜像推送至局域网仓库

执行顺序为：启动 Registry → 配置 HTTP 仓库访问 → 手动导入 BuildKit → 配置 Runner → 运行流水线 → 部署产出的业务镜像。

在能够访问 Docker Hub 和局域网仓库、且已配置上述 HTTP 仓库访问的主机上执行。使用与 CI 构建节点相同的架构，以下普通 pull/tag/push 只导入当前平台镜像：

```bash
set -e
docker pull moby/buildkit:buildx-stable-1
docker tag moby/buildkit:buildx-stable-1 192.168.175.130:5000/ci/buildkit:buildx-stable-1
docker push 192.168.175.130:5000/ci/buildkit:buildx-stable-1
curl -fsS http://192.168.175.130:5000/v2/ci/buildkit/tags/list
docker pull 192.168.175.130:5000/ci/buildkit:buildx-stable-1
```

### 2. 安装并配置 GitLab Runner

在 Runner 主机先安装并启动 Docker Engine，再安装 Runner（以下为 Debian/Ubuntu 命令）：

```bash
curl -L "https://packages.gitlab.com/install/repositories/runner/gitlab-runner/script.deb.sh" -o script.deb.sh
sudo bash script.deb.sh
sudo apt install gitlab-runner
sudo gitlab-runner register
```

在 GitLab 项目中创建 Runner，设置标签 `ai-assistant-docker`，注册时填写 GitLab URL 和 Runner 认证令牌，选择 `docker` executor，默认镜像可填 `docker:27.5.1-cli`。检查 `/etc/gitlab-runner/config.toml` 中对应 Runner，保留注册生成的 URL/token，并合并以下配置：

```toml
[[runners]]
  executor = "docker"
  [runners.docker]
    image = "docker:27.5.1-cli"
    privileged = true
    volumes = ["/certs/client", "/cache"]
```

`privileged` 用于启动 DinD；`/certs/client` 将 DinD 生成的客户端 TLS 证书共享给作业。不要同时挂载宿主机 `/var/run/docker.sock`，也不要把所有并发作业绑定到同一个宿主机证书目录。配置方式参见 [GitLab Docker-in-Docker 文档](https://docs.gitlab.com/ci/docker/using_docker_build/)。

```bash
sudo gitlab-runner restart
sudo gitlab-runner verify
```

随后在 GitLab 确认 Runner 在线且能接收项目的 `ai-assistant-docker` 作业。Runner 主机仍须能拉取 `node:22-bookworm-slim`、`docker:27.5.1-cli`、`docker:27.5.1-dind`；Dockerfile 基础镜像和 npm、Go、APT、Python 等依赖源也需要可达。将 BuildKit 放入局域网仓库并不意味着构建已完全离线。

### 3. 流水线执行顺序与配置职责

根目录 [.gitlab-ci.yml](.gitlab-ci.yml) 是当前流水线入口：

1. `build-web` 使用 Node.js 22、pnpm 12.26.0 构建前端，保存 `ai-chat-web/dist/` 为 artifact（有效期 1 天）。
2. `build-services` 的 9 个并行作业构建业务镜像；后端作业先将前端 artifact 复制到 `ai-chat-backend/www/`，网关的构建上下文为 `kvstore/gateway/`。过期后重试后端构建需先重新生成前端 artifact。
3. 每个作业通过 `tcp://docker:2376` 和 `/certs/client` 的 TLS 证书创建 `ci-dind` context，再在 DinD 中创建 `ci-builder`，拉取预先入库的 BuildKit 镜像，执行 `inspect --bootstrap` 启动构建器。
4. BuildKit 构建并推送 `192.168.175.130:5000/chat/<服务名>:$CI_COMMIT_SHA`，同时读写 `buildcache-$CI_COMMIT_REF_SLUG` 缓存。缓存首次不存在时正常进行完整构建；缓存标签不用于部署。

两处 HTTP 配置分别处理不同阶段：`.gitlab-ci.yml` 的 DinD `--insecure-registry` 使其能拉取 BuildKit 镜像；[ci/buildkitd.toml](ci/buildkitd.toml) 的 `http = true` 使 BuildKit 能推送业务镜像及读写缓存。两者不能互相替代，参见 [BuildKit 配置文档](https://docs.docker.com/build/buildkit/toml-configuration/)。客户端连接 DinD 的 TLS 与仓库使用 HTTP 是两条不同连接。

### 4. 验收与部署衔接

确认 `build-web` 和全部 `build-services` 作业成功，日志中构建器启动成功、业务镜像与缓存均完成推送。可在已配置 HTTP 仓库访问的部署节点验证某个产物（替换完整提交 SHA）：

```bash
docker pull 192.168.175.130:5000/chat/ai-chat-backend:<完整提交SHA>
```

当前流水线只有 `prepare`、`build` 阶段，不会执行部署，也不会更新 `1.0.0` 标签。构建成功后按上面的 Swarm 部署章节更新 Compose 标签并部署。

| 失败位置 / 现象 | 优先检查 |
| --- | --- |
| 作业一直 pending | Runner 在线状态、`ai-assistant-docker` 标签及项目/受保护分支权限 |
| DinD 连接或证书失败 | `privileged`、`/certs/client` 共享、服务别名 `docker`、2376 端口及 CI 的 TLS 环境变量 |
| bootstrap 提示 BuildKit 镜像不存在 | 先执行第 1 节入库，核对仓库地址与标签 |
| 拉取 BuildKit 时提示 HTTP/HTTPS 不匹配 | DinD 的 `--insecure-registry` |
| 推送业务镜像或缓存时提示 HTTP/HTTPS 不匹配 | `ci/buildkitd.toml` 是否传入构建器、仓库地址是否一致 |
| 后端缺少 dist/index.html | 前端作业是否成功、artifact 是否已过期 |
| 构建成功但服务未更新 | 是否使用本次完整 SHA 修改 Compose 并执行 stack deploy |

</details>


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
以下为从仓库根目录执行的独立服务示例；已通过 Stack 部署时无需重复创建。

1.镜像构建并推送
```
docker build -t 192.168.175.130:5000/chat/tokenizer:1.0.0 ./tokenizer
docker push 192.168.175.130:5000/chat/tokenizer:1.0.0
```
2.服务启动
```
docker service create --name 2404-tokenizer \
-p 3002:3002 --replicas 2 \
--with-registry-auth \
192.168.175.130:5000/chat/tokenizer:1.0.0
```
</details>