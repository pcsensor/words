"""Run with python3 scripts/import_pdf.py source.pdf (requires pdfplumber)."""
import collections
import json
from pathlib import Path
import sys

import pdfplumber

rows = []
with pdfplumber.open(sys.argv[1]) as source:
    if len(source.pages) != 26:
        raise ValueError("Expected cover and 25 vocabulary pages")
    for page in source.pages[1:]:
        tables = sorted(page.find_tables(), key=lambda t: t.bbox[0])
        if len(tables) != 2:
            raise ValueError(f"Unexpected layout on page {page.page_number}")
        for table in tables:
            data = table.extract()
            if len(data) != 21 or data[0] != ["单词", "词性", "语义"]:
                raise ValueError(f"Unexpected table on page {page.page_number}")
            for term, pos, meaning in data[1:]:
                if not all((term, pos, meaning)):
                    raise ValueError(f"Empty cell on page {page.page_number}")
                rows.append(dict(term=term, pos=pos, meaning=meaning.replace("\n", ""), page=page.page_number))

counts = collections.Counter(r["term"].lower() for r in rows)
print(len(rows), "rows,", len(counts), "unique headwords")
print("Repeated terms:", {k: v for k, v in counts.items() if v > 1})
out = Path(__file__).resolve().parents[1] / "words.json"
out.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf8")
