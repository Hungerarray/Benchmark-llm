from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from transformers import AutoModelForCausalLM, AutoTokenizer, pipeline
import torch
import os
import uvicorn

# === CONFIG ===
MODEL_PATH = "./models/Llama-3.2-1B"
PORT = 8000

if not os.path.exists(MODEL_PATH):
    raise FileNotFoundError(f"Model directory not found: {MODEL_PATH}")

print(f"Loading Llama 3.2 1B model from {MODEL_PATH} on CPU ...")

# === LOAD MODEL LOCALLY ===
tokenizer = AutoTokenizer.from_pretrained(MODEL_PATH)
model = AutoModelForCausalLM.from_pretrained(MODEL_PATH, torch_dtype=torch.float32)

# Create pipeline for text generation
generator = pipeline(
    "text-generation",
    model=model,
    tokenizer=tokenizer,
    device=-1,  # CPU
)

# === FASTAPI APP ===
app = FastAPI(title="Llama 3.2 1B Local API (CPU)", version="1.0")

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
        outputs = generator(
            req.prompt,
            max_new_tokens=req.max_new_tokens,
            temperature=req.temperature,
            top_p=req.top_p,
            do_sample=True,
        )
        return {"prompt": req.prompt, "output": outputs[0]["generated_text"]}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))

if __name__ == "__main__":
    uvicorn.run("server_llama_cpu:app", host="0.0.0.0", port=PORT, reload=False)

