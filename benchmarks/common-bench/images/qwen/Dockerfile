FROM python:3.11-slim

WORKDIR /app

# Install build dependencies for llama-cpp-python
RUN apt-get update && apt-get install -y \
    build-essential \
    cmake \
    && rm -rf /var/lib/apt/lists/*

# Install Python dependencies
RUN pip install --no-cache-dir llama-cpp-python fastapi uvicorn

# Copy GGUF model file
COPY ./models/qwen2.5-3b-instruct-q5_k_m.gguf /app/models/qwen2.5-3b-instruct-q5_k_m.gguf
COPY server.py /app/server.py

EXPOSE 8000
CMD ["python", "server.py"]

