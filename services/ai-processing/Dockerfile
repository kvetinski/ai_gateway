FROM python:3.12-slim-bookworm
ENV PYTHONUNBUFFERED=1 PIP_DISABLE_PIP_VERSION_CHECK=1 OMP_NUM_THREADS=1 TOKENIZERS_PARALLELISM=false
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir torch==2.7.1 --index-url https://download.pytorch.org/whl/cpu && pip install --no-cache-dir -r requirements.txt
RUN python -c "import spacy; spacy.load('en_core_web_sm')"
RUN python -c "from sentence_transformers import SentenceTransformer; SentenceTransformer('sentence-transformers/all-MiniLM-L6-v2',revision='c9745ed1d9f207416be6d2e6f8de32d1f16199bf').save('/model')"
# safetensors exports weights as mode 0600. Inference runs without root.
RUN chmod 0444 /model/model.safetensors
ENV HF_HUB_OFFLINE=1
COPY app.py .
USER 65532
RUN python -c "import app; assert app.encoder.get_sentence_embedding_dimension() == 384; assert app.redact(app.Batch(texts=['alice@example.org']))['texts'] == ['[EMAIL_1]']"
CMD ["uvicorn","app:app","--host","0.0.0.0","--port","8000","--no-access-log"]
