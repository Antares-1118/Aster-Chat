import argparse
from concurrent import futures
import hmac
import logging
import signal

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc
import yaml

import filter_pb2
import filter_pb2_grpc
from extractor import KeywordExtractor


class KeywordService(filter_pb2_grpc.FilterServicer):
    def __init__(self, extractor, access_token):
        self.extractor = extractor
        self.authorization = ("Bearer " + access_token).encode()

    def FindAll(self, request, context):
        authorization = dict(context.invocation_metadata()).get("authorization", "")
        if not hmac.compare_digest(authorization.encode(), self.authorization):
            context.abort(grpc.StatusCode.UNAUTHENTICATED, "鉴权失败")
        if len(request.text) > self.extractor.max_length:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "输入文本过长")
        return filter_pb2.FindAllRes(keywords=self.extractor.extract(request.text))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--config", default="/app/config.yaml")
    args = parser.parse_args()
    with open(args.config, encoding="utf-8") as source:
        config = yaml.safe_load(source)["server"]
    access_token = config["accessToken"]
    if not isinstance(access_token, str) or not access_token:
        raise ValueError("关键词服务必须配置访问令牌")
    extractor = KeywordExtractor()
    # 单个工作线程复用分词器，避免重复加载词典。
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=1))
    filter_pb2_grpc.add_FilterServicer_to_server(KeywordService(extractor, access_token), server)
    health_service = health.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_service, server)
    health_service.set("", health_pb2.HealthCheckResponse.SERVING)
    address = f"{config.get('ip') or '0.0.0.0'}:{config.get('port', 50051)}"
    if not server.add_insecure_port(address):
        raise RuntimeError("关键词服务端口绑定失败")
    signal.signal(signal.SIGTERM, lambda *_: server.stop(5))
    server.start()
    logging.info("关键词分词服务已启动，监听 %s", address)
    server.wait_for_termination()


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    main()
