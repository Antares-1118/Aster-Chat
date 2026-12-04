import chromadb
from chromadb.utils.embedding_functions import SentenceTransformerEmbeddingFunction

ef = SentenceTransformerEmbeddingFunction(model_name="BAAI/bge-small-zh-v1.5")
client = chromadb.PersistentClient(path="./chroma_db")
col = client.get_or_create_collection(name="key_store", embedding_function=ef)

def add_key(key: str, text: str):
    col.add(ids=[key], documents=[text])

def search_key(query: str, topk: int):
    return col.query(query_texts=[query], n_results=topk)

def get_by_key(key: str):
    return col.get(ids=[key])