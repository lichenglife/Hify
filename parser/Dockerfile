# Hify 文档解析微服务(CLAUDE.md §3.6 / §5.2)
# 解析 PDF/Word/PPT/HTML 为纯文本,供 Hify Go 主服务调用。
FROM python:3.11-slim

# unstructured 依赖:libmagic(类型检测)+ poppler-utils(PDF)。
# tesseract(OCR)二期装(扫描件 PDF)。
RUN apt-get update && apt-get install -y --no-install-recommends \
    libmagic1 \
    poppler-utils \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY . .

EXPOSE 8000
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8000"]
