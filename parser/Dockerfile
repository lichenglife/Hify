# Hify 文档解析微服务(CLAUDE.md §3.6 / §5.2)
# 解析 PDF/Word/PPT/HTML 为纯文本,供 Hify Go 主服务调用。
FROM python:3.11-slim

# 国内镜像源加速构建(pip 清华源 + apt 阿里云源)。
# 生产环境在国外可去掉这两段。
ENV PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
ENV PIP_TRUSTED_HOST=pypi.tuna.tsinghua.edu.cn
RUN sed -i 's|deb.debian.org|mirrors.aliyun.com|g' /etc/apt/sources.list.d/debian.sources 2>/dev/null \
    || sed -i 's|deb.debian.org|mirrors.aliyun.com|g' /etc/apt/sources.list 2>/dev/null || true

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
