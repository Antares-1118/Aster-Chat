# embedding

独立的文本向量生成服务，使用 FastAPI 和 Sentence Transformers。
模型默认从 `models/bge-small-zh-v1.5` 加载，输出 512 维归一化向量。
服务不保存问答或向量索引；聊天服务通过 gRPC 网关将数据存入 kestrel。

## 接口

`POST /embed`：

```json
{"text":"rbtree,C语言"}
```

响应为 `{"vector":[...],"dimension":512,"model":"bge-small-zh-v1.5"}`。

`GET /health` 返回模型标识、维度和就绪状态。模型加载完成后才可响应。

## 本地运行

从仓库根目录执行，先准备完整模型目录：

```bash
cd embedding
python3 -m pip install -r requirements.txt
python3 -m uvicorn main:app --host 0.0.0.0 --port 8001
```

支持环境变量 `EMBEDDING_MODEL_PATH`、`EMBEDDING_MODEL_ID` 和
`EMBEDDING_DIMENSION`。更换模型时，需要同步聊天服务的 `vectorDB.model`、
`vectorDB.dimension` 与 kestrel 的 `vector_dim`，并重新建立向量索引。

## Docker

从仓库根目录构建：

```bash
docker build -t 192.168.175.130:5000/chat/embedding:1.0.0 ./embedding
docker push 192.168.175.130:5000/chat/embedding:1.0.0
```

Stack 中的服务名为 `embedding`，聊天服务访问 `http://embedding:8001`。
端口不对宿主机发布。模型文件在构建时复制进镜像，运行时使用离线模式。
模型缓存的逻辑卷名为 `embedding-model-cache`，底层沿用已有卷
`ai-chat-stack_vecdb-model-cache`，避免更名导致缓存丢失。

基础镜像使用 `quay.io/0voice/ubuntu:22.04`，
与参考项目保持相同镜像来源，并使用 Ubuntu 的 glibc 环境运行 PyTorch。
无需从源码编译 Python。

镜像内使用 `/opt/venv` 虚拟环境，并固定 pip 24.3.1、setuptools 75.6.0 和 wheel 0.45.1。
依赖安装完成后执行 `pip check`，避免使用 Ubuntu 系统自带的旧版 pip 解析项目依赖。

Docker 构建固定安装 `torch==2.5.1+cpu`：普通依赖使用清华 PyPI 镜像，
CPU wheel 使用 `--find-links https://download.pytorch.org/whl/cpu/torch/`。
`--find-links` 只读取页面上的安装包链接，不会递归进入子目录，因此不能写成
`https://download.pytorch.org/whl/cpu`，否则会找不到 `+cpu` 版本。
构建节点仍需能够访问 PyTorch 下载站点；升级 pip 不能修复索引地址错误。
