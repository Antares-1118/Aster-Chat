FROM python:3.10-slim
WORKDIR /app
ENV PYTHONUNBUFFERED=1 \
    HF_HOME=/app/model_cache \
    HF_ENDPOINT=https://hf-mirror.com
RUN pip install --no-cache-dir torch \
    --index-url https://download.pytorch.org/whl/cpu \
    --extra-index-url https://pypi.org/simple
RUN HTTP_PROXY= HTTPS_PROXY= ALL_PROXY= \
    http_proxy= https_proxy= all_proxy= \
    NO_PROXY='*' no_proxy='*' \
    PIP_PROXY= PIP_CONFIG_FILE=/dev/null \
    python -m pip install --no-cache-dir \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple \
    chromadb fastapi uvicorn sentence-transformers
COPY main.py embedding.py ./
EXPOSE 8001
COPY models/bge-small-zh-v1.5 /app/models/bge-small-zh-v1.5
ENV HF_HUB_OFFLINE=1 \
    TRANSFORMERS_OFFLINE=1
CMD ["python", "-m", "uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8001", "--workers", "1"]
