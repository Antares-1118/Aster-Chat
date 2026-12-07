# ai-chat-vecdb

基于 FastAPI 和 ChromaDB 的简单文本向量检索服务，使用 `BAAI/bge-small-zh-v1.5` 生成向量。

## 启动

在已配置的 Python 环境中安装依赖并启动：

```bash
conda activate vecdb
cd ~/ai-assistant/ai-chat-vecdb
python -m pip install fastapi uvicorn chromadb sentence-transformers
python main.py
```

首次启动需要从 Hugging Face 下载模型

- 服务地址：`http://127.0.0.1:8001`
- 数据保存在启动目录下的 `./chroma_db`，重启后保留；建议始终从本项目目录启动。

## 接口

当前写入接口只接收 `key`，它同时作为 (1)记录ID (2)待嵌入的文本 (3)用于向量查询的文本。

### 写入文本：POST /embed

```bash
curl -X POST http://127.0.0.1:8001/embed \
  -H 'Content-Type: application/json' \
  -d '{"key":"your key"}'
```

返回：

```json
{"ok":true,"key":"your key"}
```

使用不同的 `key` 写入不同记录；此接口不是更新接口。


### 语义搜索：POST /search

这里的 `key` 是查询文本。服务将其嵌入成向量，返回最接近的 1 条记录：

```bash
curl -X POST http://127.0.0.1:8001/search \
  -H 'Content-Type: application/json' \
  -d '{"key":"your key"}'
```

主要返回字段：

| 字段 | 说明 |
| --- | --- |
| `ids` | 命中记录的 ID |
| `documents` | 命中记录的原文 |
| `distances` | 集合使用的向量距离，越小越相似 |
| `cosine_similarities` | 直接用向量计算的余弦相似度，范围为 -1～1，越大越相似；零向量时为 `null` |



## Docker Stack 部署

在仓库根目录执行：

```bash
docker build -t 192.168.175.130:5000/chat/ai-chat-vecdb:1.0.0 ./ai-chat-vecdb
docker push 192.168.175.130:5000/chat/ai-chat-vecdb:1.0.0
docker stack deploy -c ai-chat-stack/compose.yaml ai-chat-stack
docker service ps ai-chat-stack_ai-chat-vecdb
docker service logs -f ai-chat-stack_ai-chat-vecdb
```

Stack 内访问地址为 `http://ai-chat-vecdb:8001`，已同步到聊天服务配置；不发布宿主机端口。聊天服务的 Docker config 名称已升级为 `chat-ai-chat-service-confv11`，以应用新的地址。

部署配置使用单副本、单 Uvicorn worker，并固定到主机名为 `ubuntu` 的 Swarm 节点。更新时先停止旧任务，再启动新任务，避免两个进程同时使用本地 Chroma 数据目录。

- 数据目录：节点上的 `/home/hjz/ai-assistant/ai-chat-vecdb/chroma_db` 挂载到 `/app/chroma_db`，保留已有向量数据。部署前确认目录存在，并停止原先使用该目录的本地向量服务。
- 模型缓存：通过命名卷 `vecdb-model-cache` 保存到 `/app/model_cache`。首次启动会下载模型，健康检查预留 15 分钟启动时间；网络较慢时可增加 `start_period`。
- 健康检查：`GET /health`；模型和 Chroma 初始化完成后才能响应。
- 若更换部署节点，需要同步修改 `node.hostname` 约束和数据挂载路径，并迁移数据；本地目录和模型卷不会自动跨节点复制。

镜像使用 Python slim 和 CPU 版 PyTorch，通过 `python -m uvicorn main:app` 启动。`HF_ENDPOINT` 默认指向 `https://hf-mirror.com`，可以通过容器环境变量覆盖。
