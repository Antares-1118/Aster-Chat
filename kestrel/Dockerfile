# 构建上下文为 kestrel 源码目录，需要先初始化子模块。
FROM quay.io/0voice/ubuntu:22.04 AS build
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential liburing-dev libibverbs-dev zlib1g-dev && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY . .
# 不使用 -march=native，确保镜像可在相同架构的其他节点运行。
RUN test -f NtyCo/Makefile && test -f src/kvengine/hnswlib/hnswlib/hnswlib.h \
    && make kestrel CFLAGS='-DMEM_BACKEND=MEM_BACKEND_CUSTOM -O3 -DNDEBUG' \
    && strip kestrel
FROM quay.io/0voice/ubuntu:22.04
RUN apt-get update && apt-get install -y --no-install-recommends \
    liburing2 libibverbs1 zlib1g libstdc++6 python3 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /src/kestrel /app/kestrel
RUN mkdir /data
EXPOSE 6379
ENTRYPOINT ["/app/kestrel"]
CMD ["/app/config.ini"]
