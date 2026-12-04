# 编译阶段
FROM quay.io/0voice/ubuntu:22.04 AS stage0
RUN sed -i 's/archive.ubuntu.com/mirrors.aliyun.com/g' /etc/apt/sources.list && \
    apt-get update && apt-get install -y --no-install-recommends \
    build-essential liburing-dev libibverbs-dev zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY . .
# 静态编译
RUN make kvstore CFLAGS="-O2 -DNDEBUG -DMEM_BACKEND=MEM_BACKEND_CUSTOM"

# 运行阶段
FROM quay.io/0voice/ubuntu:22.04 AS stage1
WORKDIR /app/
# 配置、资源文件
RUN sed -i 's/archive.ubuntu.com/mirrors.aliyun.com/g' /etc/apt/sources.list && \
    apt-get update && apt-get install -y --no-install-recommends \
    build-essential liburing-dev libibverbs-dev zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*


COPY ./config/config.ini /app/config.ini
COPY --from=stage0 /src/kvstore /app/kvstore

ENTRYPOINT ["./kvstore"]
CMD ["/app/config.ini"]

