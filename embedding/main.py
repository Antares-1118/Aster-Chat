from fastapi import FastAPI
from pydantic import BaseModel, Field
from embedding import DIMENSION, MODEL_ID, embed_text

app = FastAPI()


class EmbedRequest(BaseModel):
    text: str = Field(min_length=1, max_length=100000)


@app.get("/health")
def health():
    return {"ok": True, "dimension": DIMENSION, "model": MODEL_ID}


@app.post("/embed")
def embed(req: EmbedRequest):
    return {"vector": embed_text(req.text), "dimension": DIMENSION, "model": MODEL_ID}
