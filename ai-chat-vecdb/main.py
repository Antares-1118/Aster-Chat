#!/usr/bin/env python3

from fastapi import FastAPI
from pydantic import BaseModel
from embedding import add_key, search_key

app = FastAPI()

@app.get("/health")
def health():
    return {"ok": True}

class AddReq(BaseModel):
    key: str

class SearchReq(BaseModel):
    key: str

@app.post("/embed")
def embed_add(req: AddReq):
    add_key(req.key)
    return {"ok": True, "key": req.key}

@app.post("/search")
def search(req: SearchReq):
    r = search_key(req.key, 1)
    return r
'''
@app.get("/get")
def get(key: str):
    return get_by_key(key)
'''
if __name__ == "__main__":
    import uvicorn
    uvicorn.run("main:app", host="0.0.0.0", port=8001)
