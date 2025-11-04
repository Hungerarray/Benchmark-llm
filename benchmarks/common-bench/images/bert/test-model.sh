#!/usr/bin/env bash

curl -X POST http://localhost:8000/embed \
  -H "Content-Type: application/json" \
  -d '{"texts":["The quick brown fox."]}'
