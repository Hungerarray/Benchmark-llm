from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from llama_cpp import Llama
import os
import uvicorn

# === CONFIG ===
MODEL_PATH = "./models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"
PORT = 8000
DEVICE = "cpu"

if not os.path.exists(MODEL_PATH):
    raise FileNotFoundError(f"Model file not found: {MODEL_PATH}")

print(f"Loading Mistral 7B Instruct model from {MODEL_PATH} on CPU ...")

# === LOAD GGUF MODEL ===
model = Llama(
    model_path=MODEL_PATH,
    n_ctx=2048,  # Context window
    n_threads=2,  # Number of CPU threads
    n_gpu_layers=0,  # CPU only
    verbose=False,
)

print("Model loaded successfully!")

# === FASTAPI APP ===
app = FastAPI(title="Mistral 7B Instruct Local API (CPU)", version="1.0")

class InferRequest(BaseModel):
    prompt: str
    max_new_tokens: int = 128
    temperature: float = 0.7
    top_p: float = 0.9

@app.get("/health")
def health():
    return {"status": "ok", "device": DEVICE, "model": MODEL_PATH}

@app.post("/infer")
def infer(req: InferRequest):
    try:
        response = model(
            req.prompt,
            max_tokens=req.max_new_tokens,
            temperature=req.temperature,
            top_p=req.top_p,
            echo=False,
            stop=["</s>", "[INST]", "[/INST]"],
        )
        generated_text = response["choices"][0]["text"]
        return {"prompt": req.prompt, "output": req.prompt + generated_text}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))

if __name__ == "__main__":
    uvicorn.run("server:app", host="0.0.0.0", port=PORT, reload=False)

