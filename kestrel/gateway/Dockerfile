# 与其他服务统一使用 Ubuntu 镜像源。
FROM quay.io/0voice/ubuntu:22.04
RUN apt-get update && apt-get install -y --no-install-recommends \
    python3 python3-venv ca-certificates \
    && rm -rf /var/lib/apt/lists/*
# 独立虚拟环境避免使用系统旧版 pip。
ENV VIRTUAL_ENV=/opt/venv
ENV PATH="/opt/venv/bin:${PATH}" PYTHONUNBUFFERED=1
RUN python3 -m venv /opt/venv \
    && python3 -m pip install --no-cache-dir --upgrade 'pip==24.3.1' \
    --index-url https://pypi.org/simple
WORKDIR /app
COPY requirements.txt ./
RUN python3 -m pip install --no-cache-dir -r requirements.txt \
    --index-url https://pypi.org/simple \
    && python3 -m pip check
COPY server.py ./
COPY proto/ ./proto/
# 使用镜像内安装的工具重新生成协议代码，确保与运行时版本一致。
RUN python3 -m grpc_tools.protoc -I proto \
    --python_out=proto --grpc_python_out=proto proto/kvstore.proto
EXPOSE 50051
# 通过网关读取不存在的键，检查网关和存储后端连通性，不写入数据。
HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=3 \
    CMD PYTHONPATH=/app/proto python3 -c 'import grpc,kvstore_pb2 as p,kvstore_pb2_grpc as r; r.KVStoreStub(grpc.insecure_channel("127.0.0.1:50051")).Get(p.KeyRequest(key=b"__health__"),timeout=3)'
ENTRYPOINT ["python3", "server.py"]
CMD ["--listen", "0.0.0.0:50051", "--host", "kestrel", "--port", "6379"]
