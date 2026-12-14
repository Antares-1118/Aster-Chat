# 使用项目统一镜像源的 Ubuntu 基础镜像。
FROM quay.io/0voice/ubuntu:22.04
RUN apt-get update && apt-get install -y --no-install-recommends \
    python3 python3-venv ca-certificates \
    && rm -rf /var/lib/apt/lists/*
ENV VIRTUAL_ENV=/opt/venv
ENV PATH="/opt/venv/bin:${PATH}" PYTHONUNBUFFERED=1
RUN python3 -m venv /opt/venv \
    && python3 -m pip install --no-cache-dir --upgrade pip==24.3.1 \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple
WORKDIR /app
COPY requirements.txt ./
# 构建时安装 Jieba，运行时使用包内默认词典。
RUN python3 -m pip install --no-cache-dir -r requirements.txt \
    --index-url https://pypi.tuna.tsinghua.edu.cn/simple \
    && python3 -m pip check
COPY proto ./proto
RUN python3 -m grpc_tools.protoc -Iproto --python_out=. --grpc_python_out=. proto/filter.proto
COPY extractor.py server.py healthcheck.py stopwords.txt synonyms.json ./
RUN python3 -c "from extractor import KeywordExtractor; KeywordExtractor()"
EXPOSE 50051
CMD ["python3", "server.py", "--config=/app/config.yaml"]
