from sentence_transformers import SentenceTransformer

SentenceTransformer('sentence-transformers/bert-base-nli-mean-tokens').save('./models/bert')
