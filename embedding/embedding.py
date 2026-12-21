"""仅负责生成向量；所有需要持久化的记录和向量均保存在 kestrel。"""
import os
from sentence_transformers import SentenceTransformer

MODEL_PATH = os.getenv("EMBEDDING_MODEL_PATH", "./models/bge-small-zh-v1.5")
MODEL_ID = os.getenv("EMBEDDING_MODEL_ID", "bge-small-zh-v1.5")
DIMENSION = int(os.getenv("EMBEDDING_DIMENSION", "512"))
model = SentenceTransformer(MODEL_PATH, device="cpu")
if model.get_sentence_embedding_dimension() != DIMENSION:
    raise RuntimeError("embedding model dimension does not match EMBEDDING_DIMENSION")


def embed_text(text: str):
    return model.encode(text, normalize_embeddings=True).tolist()
