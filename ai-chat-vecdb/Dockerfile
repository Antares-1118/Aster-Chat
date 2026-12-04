FROM quay.io/0voice/python:3.10-alpine
WORKDIR /app
ENV PORT 8001

ADD ./main.py /app
ADD ./embedding.py /app

RUN pip install -i  https://pypi.tuna.tsinghua.edu.cn/simple --trusted-host pypi.tuna.tsinghua.edu.cn  --upgrade pip
RUN pip install --root-user-action=ignore -i https://pypi.tuna.tsinghua.edu.cn/simple --trusted-host pypi.tuna.tsinghua.edu.cn chromadb fastapi uvicorn sentence-transformers

CMD ["sh","-c","nuxt --port ${PORT} --module ai-chat-vecdb.py --workers 1"]