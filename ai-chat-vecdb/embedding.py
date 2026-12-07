import math
import os

os.environ.setdefault("HF_ENDPOINT", "https://hf-mirror.com")

import chromadb
from chromadb.utils.embedding_functions import SentenceTransformerEmbeddingFunction

ef = SentenceTransformerEmbeddingFunction(
    model_name="./models/bge-small-zh-v1.5"
)
client = chromadb.PersistentClient(path="./chroma_db")
col = client.get_or_create_collection(name="key_store", embedding_function=ef)

def add_key(key: str):
    col.add(ids=[key], documents=[key])

def search_key(query: str, topk: int):
    query_vectors = ef([query])
    result = col.query(
        query_embeddings=query_vectors,
        n_results=topk,
        include=["documents", "metadatas", "distances", "embeddings"],
    )
    result["cosine_similarities"] = [
        [_cosine_similarity(query_vector, vector) for vector in vectors]
        for query_vector, vectors in zip(query_vectors, result["embeddings"])
    ]
    # Keep the response compact; vectors are only needed to calculate scores.
    result["embeddings"] = None
    result["included"] = [field for field in result["included"] if field != "embeddings"]
    return result

def _cosine_similarity(left, right):
    left = [float(value) for value in left]
    right = [float(value) for value in right]
    denominator = math.hypot(*left) * math.hypot(*right)
    if denominator == 0:
        return None
    score = math.fsum(a * b for a, b in zip(left, right)) / denominator
    return max(-1.0, min(1.0, score))
'''
def get_by_key(key: str):
    return col.get(ids=[key])
'''