"""本地答案判定服务：python3 server.py --model-url http://127.0.0.1:8000/v1"""
import argparse
import json
import os
import time
import logging
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.request import Request, urlopen
from urllib.error import HTTPError, URLError

PROMPT = '''你是严格的缓存问题等价性判定器。只比较“当前问题”和“缓存问题”，不要根据缓存答案推断或放宽判断。先在内部逐步判断，最后只输出 JSON，不能输出解释或思考过程。

仅当两个问题要求得到同一份答案时，match 才为 true。措辞、语序、礼貌用语或缩写不同可以视为等价。

任何明确约束不一致都必须为 false。

最终只输出 JSON：{"match":true} 或 {"match":false}。'''

def validate(payload):
    if not isinstance(payload, dict) or not isinstance(payload.get('question'), str) or not payload['question'].strip():
        raise ValueError('question must be a nonempty string')
    candidates = payload.get('candidates')
    if not isinstance(candidates, list) or not 1 <= len(candidates) <= 3:
        raise ValueError('expected 1..3 candidates')
    ids = set()
    for c in candidates:
        if not isinstance(c, dict) or any(not isinstance(c.get(k), str) for k in ('id', 'question', 'answer')):
            raise ValueError('invalid candidate')
        if not c['id'] or c['id'] in ids or not c['answer'].strip():
            raise ValueError('empty or duplicate candidate')
        ids.add(c['id'])
    return ids


def judge_candidate(question, candidate, url, model, timeout):
    body = {'model': model, 'temperature': 0, 'max_tokens': 256,
            'chat_template_kwargs': {'enable_thinking': True},
            'response_format': {'type': 'json_schema', 'json_schema': {'name': 'answer-match', 'schema': {'type': 'object', 'properties': {'match': {'type': 'boolean'}}, 'required': ['match'], 'additionalProperties': False}}},
            'messages': [{'role': 'system', 'content': PROMPT},
                         {'role': 'user', 'content': json.dumps(
                             {'current_question': question,
                              'cached_question': candidate['question']}, ensure_ascii=False)}]}
    headers = {'Content-Type': 'application/json'}
    if os.environ.get('JUDGE_MODEL_API_KEY'):
        headers['Authorization'] = 'Bearer ' + os.environ['JUDGE_MODEL_API_KEY']
    request = Request(url.rstrip('/') + '/chat/completions',
                      data=json.dumps(body).encode(), headers=headers)
    with urlopen(request, timeout=timeout) as response:
        result = json.loads(response.read(1024 * 1024))
    try:
        choice = result['choices'][0]
        if choice.get('finish_reason') != 'stop':
            logging.warning('judge rejected reason=incomplete_generation')
            return False
        content = choice['message']['content']
        if not isinstance(content, str):
            logging.warning('judge rejected reason=invalid_content_type')
            return False
        verdict = json.loads(content)
    except json.JSONDecodeError as exc:
        logging.warning('judge rejected reason=invalid_verdict_json chars=%d line=%d column=%d',
                        len(content), exc.lineno, exc.colno)
        return False
    except (KeyError, IndexError, TypeError, AttributeError):
        logging.warning('judge rejected reason=invalid_model_response_shape')
        return False
    if not isinstance(verdict, dict):
        logging.warning('judge rejected reason=invalid_verdict_type')
        return False
    # 仅接受 JSON 布尔值 true，拒绝字符串 "true"、数字 1 等值。
    return verdict.get('match') is True


def select(payload, url, model, timeout):
    validate(payload)
    deadline = time.monotonic() + timeout
    # 逐条独立审核，避免“给出候选就必须选一个”的选择偏差。
    for candidate in payload['candidates']:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            return None
        accepted = judge_candidate(payload['question'], candidate, url, model, remaining)
        if accepted:
            return candidate['id']
    return None


class Handler(BaseHTTPRequestHandler):
    def reply(self, status, body):
        content = json.dumps(body).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(content)))
        self.end_headers()
        self.wfile.write(content)

    def do_POST(self):
        if self.path != '/judge':
            self.reply(404, {'error': 'not found'})
            return
        try:
            length = int(self.headers.get('Content-Length', '0'))
            if not 0 < length <= 1024 * 1024:
                raise ValueError('invalid request size')
            payload = json.loads(self.rfile.read(length))
            validate(payload)
        except (ValueError, TypeError):
            self.reply(400, {'error': 'invalid request'})
            return
        try:
            selected = select(payload, self.server.model_url, self.server.model, self.server.model_timeout)
        except Exception as exc:
            # 只记录分类与状态，不输出异常正文（可能包含用户数据或凭证）。
            kind = type(exc).__name__
            status = 502
            if isinstance(exc, HTTPError):
                reason = 'upstream_http_%d' % exc.code
            elif isinstance(exc, TimeoutError) or (isinstance(exc, URLError) and isinstance(exc.reason, TimeoutError)):
                reason = 'upstream_timeout'
                status = 504
            elif isinstance(exc, URLError):
                reason = 'upstream_connection_failed'
            elif isinstance(exc, json.JSONDecodeError):
                reason = 'invalid_upstream_json'
            else:
                reason = 'internal_error'
            logging.error('judge failed request=%s reason=%s exception=%s',
                          self.headers.get('X-Request-ID', '-')[:80], reason, kind)
            self.reply(status, {'error': reason})
            return
        self.log_message('judge request=%s candidates=%d selected_id=%s',
                         self.headers.get('X-Request-ID', '-')[:80],
                         len(payload['candidates']), selected)
        self.reply(200, {'selected_id': selected})


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host', default='127.0.0.1')
    parser.add_argument('--port', type=int, default=8002)
    parser.add_argument('--model-url', default='http://127.0.0.1:8000/v1')
    parser.add_argument('--model', default='/home/hjz1/models/qwen/master', help='本地推理服务实际暴露的模型名')
    parser.add_argument('--timeout', type=float, default=25)
    args = parser.parse_args()
    logging.basicConfig(level=logging.WARNING)
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    server.model_url, server.model, server.model_timeout = args.model_url, args.model, args.timeout
    server.serve_forever()
