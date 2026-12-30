import os
from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from fastapi import FastAPI
from pydantic import BaseModel, Field
from presidio_analyzer import AnalyzerEngine
from presidio_analyzer.predefined_recognizers import EmailRecognizer
from tldextract import TLDExtract
from presidio_analyzer.nlp_engine import NlpEngineProvider
from threading import Lock
from sentence_transformers import SentenceTransformer

class OfflineEmailRecognizer(EmailRecognizer):
    """Use the bundled suffix list so request processing never needs a lookup."""

    suffixes = TLDExtract(cache_dir=None, suffix_list_urls=())

    def validate_result(self, pattern_text: str):
        return bool(self.suffixes(pattern_text).fqdn)


app = FastAPI(docs_url=None, redoc_url=None)
if os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"):
    provider = TracerProvider()
    provider.add_span_processor(BatchSpanProcessor(OTLPSpanExporter()))
    trace.set_tracer_provider(provider)
    FastAPIInstrumentor.instrument_app(app, excluded_urls="healthz")

engine = NlpEngineProvider(nlp_configuration={
    "nlp_engine_name": "spacy",
    "models": [{"lang_code": "en", "model_name": "en_core_web_sm"}],
}).create_engine()
analyzer = AnalyzerEngine(nlp_engine=engine, supported_languages=["en"])
analyzer.registry.remove_recognizer("EmailRecognizer")
analyzer.registry.add_recognizer(OfflineEmailRecognizer())
labels = {"EMAIL_ADDRESS": "EMAIL", "IP_ADDRESS": "IP", "PHONE_NUMBER": "PHONE",
          "CREDIT_CARD": "CARD", "PERSON": "PERSON"}
lock = Lock()
encoder = SentenceTransformer("/model", device="cpu")
encode_lock = Lock()


class Batch(BaseModel):
    texts: list[str] = Field(min_length=1, max_length=256)


@app.get("/healthz")
def health():
    return {"ok": True}


@app.post("/redact")
def redact(batch: Batch):
    mapping, counts, output = {}, {}, []
    for text in batch.texts:
        with lock:
            matches = analyzer.analyze(text=text, language="en", entities=list(labels))
        pieces, cursor = [], 0
        for match in sorted(matches, key=lambda m: (m.start, -m.end, -m.score)):
            if match.start < cursor:
                # Hide the tail of partially overlapping detections as well.
                cursor = max(cursor, match.end)
                continue
            label = labels[match.entity_type]
            value = text[match.start:match.end]
            key = (label, value)
            if key not in mapping:
                counts[label] = counts.get(label, 0) + 1
                mapping[key] = f"[{label}_{counts[label]}]"
            pieces.extend((text[cursor:match.start], mapping[key]))
            cursor = match.end
        output.append("".join(pieces) + text[cursor:])
    return {"texts": output, "counts": counts}


@app.post("/chunk")
def chunk(batch: Batch):
    groups = []
    for text in batch.texts:
        offsets = encoder.tokenizer(text, add_special_tokens=False,
                                    return_offsets_mapping=True)["offset_mapping"]
        parts = []
        for start in range(0, len(offsets), 170):
            end = min(start + 200, len(offsets))
            parts.append(text[offsets[start][0]:offsets[end - 1][1]])
            if end == len(offsets):
                break
        groups.append(parts)
    return {"chunks": groups}


@app.post("/embed")
def embed(batch: Batch):
    with encode_lock:
        vectors = encoder.encode(batch.texts, normalize_embeddings=True)
    return {"vectors": vectors.tolist()}
