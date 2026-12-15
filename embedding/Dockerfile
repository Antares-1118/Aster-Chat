# 使用统一镜像源中的 Ubuntu 镜像，兼容 PyTorch 的 glibc 安装包。
FROM quay.io/0voice/ubuntu:22.04
# 确保 Python、pip 和 CPU 推理所需的运行库齐全。
RUN apt-get update && apt-get install -y --no-install-recommends \
    python3 python3-venv ca-certificates libgomp1 libstdc++6 \
    && rm -rf /var/lib/apt/lists/*
# 使用独立虚拟环境和固定版本的 pip，避免调用 Ubuntu 自带的旧版依赖解析器。
ENV VIRTUAL_ENV=/opt/venv
ENV PATH="/opt/venv/bin:${PATH}"
RUN python3 -m venv /opt/venv \
    && /opt/venv/bin/python -m pip install --no-cache-dir --upgrade \
    'pip==24.3.1' 'setuptools==75.6.0' 'wheel==0.45.1' \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple
WORKDIR /app
ENV PYTHONUNBUFFERED=1 HF_HOME=/app/model_cache \
    HF_HUB_OFFLINE=1 TRANSFORMERS_OFFLINE=1 \
    EMBEDDING_MODEL_PATH=/app/models/bge-small-zh-v1.5 \
    EMBEDDING_MODEL_ID=bge-small-zh-v1.5 EMBEDDING_DIMENSION=512
# 普通依赖和构建依赖从清华源获取，CPU wheel 从 PyTorch 的 torch 包页面获取。
# --find-links 不递归遍历索引，必须指向直接列出 wheel 的 /cpu/torch/ 页面。
# 显式指定 +cpu，避免 pip 选中 PyPI 上包含 CUDA 依赖的版本。
RUN python3 -m pip install --no-cache-dir 'torch==2.5.1+cpu' \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple \
    --find-links https://download.pytorch.org/whl/cpu/torch/
COPY requirements.txt ./
RUN python3 -m pip install --no-cache-dir -r requirements.txt \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple \
    && python3 -m pip check
COPY main.py embedding.py ./
# 构建上下文中必须包含模型目录，具体准备方式见 README。
COPY models/bge-small-zh-v1.5 /app/models/bge-small-zh-v1.5
EXPOSE 8001
CMD ["python3", "-m", "uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8001", "--workers", "1"]
