from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from sentence_transformers import SentenceTransformer
import numpy as np
import uvicorn
import os

# === CONFIG ===
MODEL_PATH = "./models/bert"  # local directory where the model was pre-downloaded
PORT = 8000

# === VALIDATE PATH ===
if not os.path.exists(MODEL_PATH):
    raise FileNotFoundError(f"Model directory not found: {MODEL_PATH}")

print(f"Loading model from local path: {MODEL_PATH}")
model = SentenceTransformer(MODEL_PATH)

app = FastAPI(title="Local BERT Embedding API", version="1.0")

# === Request schemas ===
class EmbedRequest(BaseModel):
    texts: list[str]

class SimilarityRequest(BaseModel):
    text1: str
    text2: str


@app.get("/health")
def health():
    return {"status": "ok"}


@app.post("/embed")
def embed(req: EmbedRequest):
    """
    Generate embeddings for input texts.
    """
    try:
        embeddings = model.encode(req.texts, convert_to_numpy=True, normalize_embeddings=True)
        return {"embeddings": embeddings.tolist()}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/similarity")
def similarity(req: SimilarityRequest):
    """
    Compute cosine similarity between two texts.
    """
    emb1 = model.encode(req.text1, convert_to_numpy=True, normalize_embeddings=True)
    emb2 = model.encode(req.text2, convert_to_numpy=True, normalize_embeddings=True)
    cosine = float(np.dot(emb1, emb2.T))
    return {"similarity": cosine}


if __name__ == "__main__":
    uvicorn.run("server:app", host="0.0.0.0", port=PORT, reload=False)

