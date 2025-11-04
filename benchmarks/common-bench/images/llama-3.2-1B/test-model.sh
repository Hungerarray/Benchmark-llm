#!/usr/bin/env bash

curl -X POST http://localhost:8000/infer \
  -H "Content-Type: application/json" \
  -d '{"prompt": "Once upon a time, in a distant land,"}'
