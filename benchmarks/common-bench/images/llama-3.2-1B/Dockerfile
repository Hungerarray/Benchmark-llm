FROM python:3.11-slim

WORKDIR /app

# Install dependencies (CPU-only PyTorch)
RUN pip install --no-cache-dir torch --index-url https://download.pytorch.org/whl/cpu
RUN pip install --no-cache-dir transformers fastapi uvicorn accelerate

# Copy model (or mount via volume)
COPY ./models/Llama-3.2-1B /app/models/Llama-3.2-1B
COPY server.py /app/server.py

EXPOSE 8000
CMD ["uvicorn", "server:app", "--host", "0.0.0.0", "--port", "8000"]

