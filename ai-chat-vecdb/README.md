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


