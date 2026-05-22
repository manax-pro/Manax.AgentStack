#!/usr/bin/env python3
"""Emit a strict dense embedding JSON object for one RAG chunk payload.

When sentence-transformers is installed, the script uses MANAX_RAG_EMBEDDING_MODEL
or all-MiniLM-L6-v2 by default. A deterministic hash fallback is available only
when MANAX_ALLOW_HASH_EMBEDDING_FALLBACK=1, so production deployments do not
silently confuse lexical hashes with neural embeddings.
"""
from __future__ import annotations

import hashlib
import json
import math
import os
import pathlib
import re
import sys
from typing import List


def hash_fallback(text: str, dimensions: int = 384) -> List[float]:
    weights = [0.0] * dimensions
    for token in re.findall(r"[\w']+", text.lower()):
        digest = hashlib.sha256(token.encode("utf-8")).digest()
        index = int.from_bytes(digest[:4], "big") % dimensions
        weights[index] += 1.0
    norm = math.sqrt(sum(value * value for value in weights)) or 1.0
    return [value / norm for value in weights]


def main() -> int:
    if len(sys.argv) < 2:
        print("usage: rag_embedding_worker.py <chunk-payload.json>", file=sys.stderr)
        return 2
    payload_path = pathlib.Path(sys.argv[1])
    payload = json.loads(payload_path.read_text(encoding="utf-8"))
    text = payload.get("text", "")
    model_reference = os.environ.get("MANAX_RAG_EMBEDDING_MODEL", "sentence-transformers/all-MiniLM-L6-v2")
    findings = []
    try:
        from sentence_transformers import SentenceTransformer  # type: ignore
        model = SentenceTransformer(model_reference)
        vector = model.encode([text], normalize_embeddings=True)[0].tolist()
    except Exception as exc:
        if os.environ.get("MANAX_ALLOW_HASH_EMBEDDING_FALLBACK") != "1":
            print(f"embedding model failed and hash fallback is disabled: {exc}", file=sys.stderr)
            return 3
        vector = hash_fallback(text)
        findings.append("used deterministic hash fallback because neural embedding backend was unavailable")
        model_reference = "local_hash_fallback_not_neural"
    output = {
        "chunk_id": payload.get("chunk_id", ""),
        "text_sha256": payload.get("text_sha256", ""),
        "weights": vector,
        "model_reference": model_reference,
        "external_reference": "rag_embedding_worker.py",
        "findings": findings,
    }
    print(json.dumps(output, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
