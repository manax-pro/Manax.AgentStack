#!/usr/bin/env python3
"""Extract text and coarse provenance from text, PDF, Office, and spreadsheet files.

The script is intentionally deployment-owned: Manax starts it only through server-side
MANAX_DOCUMENT_PARSER_COMMAND. Optional libraries are used when installed:
- pypdf for PDF page text;
- python-docx for DOCX paragraphs;
- openpyxl for XLSX cell text;
- python-pptx for PPTX slide text.

Stdout is a strict ExtractionJobOutput JSON object accepted by the Go backend worker.
"""
from __future__ import annotations

import argparse
import csv
import json
import os
import pathlib
import sys
from typing import Any, Dict, List


def span(**kwargs: Any) -> Dict[str, Any]:
    return {key: value for key, value in kwargs.items() if value not in (None, "", 0)}


def read_text(path: pathlib.Path) -> tuple[str, List[Dict[str, Any]], List[str]]:
    suffix = path.suffix.lower()
    findings: List[str] = []
    spans: List[Dict[str, Any]] = []
    if suffix in {".txt", ".md", ".json", ".yaml", ".yml", ".log", ".csv"}:
        if suffix == ".csv":
            rows: List[str] = []
            with path.open("r", encoding="utf-8", errors="replace", newline="") as handle:
                reader = csv.reader(handle)
                for row_index, row in enumerate(reader, 1):
                    rows.append("\t".join(row))
                    spans.append(span(source_type="sheet", label=f"row {row_index}", sheet_name="CSV", cell_range=f"A{row_index}:Z{row_index}"))
            return "\n".join(rows), spans, findings
        return path.read_text(encoding="utf-8", errors="replace"), [span(source_type="document", label=path.name)], findings
    if suffix == ".pdf":
        try:
            from pypdf import PdfReader  # type: ignore
        except Exception as exc:  # pragma: no cover - optional dependency path
            raise RuntimeError("PDF extraction requires pypdf") from exc
        reader = PdfReader(str(path))
        pages: List[str] = []
        for page_index, page in enumerate(reader.pages, 1):
            text = page.extract_text() or ""
            if text.strip():
                pages.append(text)
                spans.append(span(source_type="page", label=f"page {page_index}", page_number=page_index))
        return "\n\n".join(pages), spans, findings
    if suffix == ".docx":
        try:
            import docx  # type: ignore
        except Exception as exc:  # pragma: no cover - optional dependency path
            raise RuntimeError("DOCX extraction requires python-docx") from exc
        document = docx.Document(str(path))
        paragraphs = [paragraph.text for paragraph in document.paragraphs if paragraph.text.strip()]
        spans.append(span(source_type="document", label="docx paragraphs"))
        return "\n".join(paragraphs), spans, findings
    if suffix == ".xlsx":
        try:
            import openpyxl  # type: ignore
        except Exception as exc:  # pragma: no cover - optional dependency path
            raise RuntimeError("XLSX extraction requires openpyxl") from exc
        workbook = openpyxl.load_workbook(str(path), read_only=True, data_only=True)
        rows: List[str] = []
        for sheet in workbook.worksheets:
            for row_index, row in enumerate(sheet.iter_rows(values_only=True), 1):
                values = [str(value) for value in row if value is not None]
                if not values:
                    continue
                rows.append(f"[{sheet.title} row {row_index}] " + "\t".join(values))
                spans.append(span(source_type="sheet", label=f"{sheet.title} row {row_index}", sheet_name=sheet.title, cell_range=f"A{row_index}:Z{row_index}"))
        return "\n".join(rows), spans, findings
    if suffix == ".pptx":
        try:
            import pptx  # type: ignore
        except Exception as exc:  # pragma: no cover - optional dependency path
            raise RuntimeError("PPTX extraction requires python-pptx") from exc
        presentation = pptx.Presentation(str(path))
        slides: List[str] = []
        for slide_index, slide in enumerate(presentation.slides, 1):
            parts: List[str] = []
            for shape in slide.shapes:
                text = getattr(shape, "text", "")
                if text.strip():
                    parts.append(text)
            if parts:
                slides.append("\n".join(parts))
                spans.append(span(source_type="slide", label=f"slide {slide_index}", slide_number=slide_index))
        return "\n\n".join(slides), spans, findings
    raise RuntimeError(f"unsupported document type: {suffix or '<none>'}")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("input", help="Path supplied by the Manax extractor worker")
    args = parser.parse_args()
    path = pathlib.Path(args.input)
    text, spans, findings = read_text(path)
    output = {
        "job_id": os.environ.get("MANAX_MEDIA_JOB_ID", ""),
        "text": text[:2_000_000],
        "language": "",
        "external_reference": f"document-parser:{path.name}",
        "findings": findings,
        "source_spans": spans[:128],
    }
    print(json.dumps(output, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        raise SystemExit(2)
