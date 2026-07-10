# RAG-002 Python Parser 服务设计

> 对应 TASKS.md MVP-RAG-002。上位约束:CLAUDE.md §3.6(parser 微服务)、§2.3(知识库 PDF/Word 支持)。
> 依赖:阶段0 RAG(MD/TXT 已支持本地直读)。本任务补 PDF/Word/PPT/HTML 解析。

---

## 1. 范围

### 做

- 新建 `parser/` FastAPI 服务:unstructured 解析 PDF/Word/PPT/HTML/邮件
- Go HTTP client 调 parser(`PARSER_URL` 已配 config)
- 上传链路按扩展名分流:MD/TXT 本地直读(已有);PDF/DOCX/PPTX/HTML 走 parser
- parser 失败 -> document status=failed + error_msg 可见
- parser Dockerfile + compose 接入(compose 已定义,补代码 + 去 profile)
- Makefile `run-parser`(本地 uvicorn 开发)

### 不做(留 RAG-003 或二期)

- 异步化(仍同步,parser 调用加超时 2min)
- OCR(tesseract 可选,二期;PDF 扫描件需 OCR,本期纯文本 PDF 可解析)
- 老格式 .doc/.ppt(需 libreoffice,二期)
- chunks(parser 只返回 text,Hify 后端 splitter 切分,保持一致)

## 2. 决策(已确认)

| # | 决策 | 取值 |
|---|---|---|
| 1 | 容器化 + 本地 | 两个都做:Dockerfile(生产)+ Makefile run-parser(本地 uvicorn) |
| 2 | 解析失败兜底 | parser 不可达/超时/空文本 -> status=failed + error_msg,不阻断其他文档 |
| 3 | 扩展名范围 | MVP:pdf/docx/pptx/html/md/txt(.doc/.ppt 二期) |
| 4 | parser 返回 | 只 {text, metadata},不返回 chunks(Hify 后端切) |

## 3. parser 服务设计(Python/FastAPI)

### 接口

```
POST /parse
Content-Type: multipart/form-data
  file: <文件>
  extract_tables: bool(可选,默认 false;表格提取,二期)
响应 200:
  { "text": "...", "metadata": {"filename":"...", "page_count":N, "format":"pdf"} }
响应 4xx/5xx:
  { "error": "...", "code": "parse_failed|unsupported_type" }
```

### 实现(parser/main.py)

```python
from fastapi import FastAPI, UploadFile, File, HTTPException
from unstructured.partition.auto import partition
# unstructured.partition.auto 按文件类型自动选 partition_pdf/docx/...

app = FastAPI(title="hify-parser")

SUPPORTED = {".pdf", ".docx", ".pptx", ".html", ".txt", ".md", ".eml"}

@app.post("/parse")
async def parse(file: UploadFile = File(...)):
    ext = "." + file.filename.rsplit(".", 1)[-1].lower() if "." in file.filename else ""
    if ext not in SUPPORTED:
        raise HTTPException(400, detail={"code": "unsupported_type", "error": f"{ext} not supported"})
    content = await file.read()
    try:
        elements = partition(file=io.BytesIO(content), file_filename=file.filename)
        text = "\n\n".join(str(e) for e in elements)
    except Exception as e:
        raise HTTPException(422, detail={"code": "parse_failed", "error": str(e)})
    if not text.strip():
        raise HTTPException(422, detail={"code": "parse_failed", "error": "empty content"})
    return {"text": text, "metadata": {"filename": file.filename, "format": ext.lstrip(".")}}

@app.get("/health")
def health(): return {"status": "ok"}
```

### 依赖(parser/requirements.txt)

```
fastapi
uvicorn[standard]
unstructured[pdf,docx,pptx,html]
# PDF: pdfminer.six(纯文本 PDF);扫描件需 OCR(二期)
python-multipart
```

### Dockerfile(parser/Dockerfile,CLAUDE.md §5.2)

```dockerfile
FROM python:3.11-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    libmagic1 poppler-utils && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
EXPOSE 8000
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8000"]
```

注:不装 tesseract(OCR 二期);装 poppler-utils(pdfminer 依赖)。

## 4. Go client 设计(backend/internal/rag/parser_client.go)

```go
type ParserClient struct {
    url    string
    http   *http.Client
}

func NewParserClient(url string) *ParserClient {
    return &ParserClient{url: url, http: &http.Client{Timeout: 2 * time.Minute}}
}

// Parse 上传文件给 parser 服务,返回解析文本。
func (c *ParserClient) Parse(ctx context.Context, filename string, data []byte) (string, error) {
    // multipart: file=...
    // POST {url}/parse
    // 解析 {text, metadata}
    // parser 不可达/超时 -> error
}
```

parser 不可达时:返回 error,service 层标 document failed。

## 5. 上传链路改造(service.go UploadDocument)

```go
// 按扩展名分流
ext := filepath.Ext(filename)
var text string
if isLocalParse(ext) {  // .md .txt
    text = string(data)  // 本地直读(已有)
} else if isParserExt(ext) {  // .pdf .docx .pptx .html
    if s.parserClient == nil || s.parserClient.url == "" {
        return failed("parser 未配置")
    }
    text, err = s.parserClient.Parse(ctx, filename, data)
    if err != nil { return failed("parser: " + err.Error()) }
} else {
    return ErrUnsupportedFileType
}
// 后续:splitter + embedding(不变)
```

allowedExts 扩充:`.md .txt .pdf .docx .pptx .html`

## 6. compose 接入

```yaml
parser:
  build:
    context: ../parser
    dockerfile: Dockerfile
  restart: unless-stopped
  healthcheck:
    test: ["CMD", "curl", "-f", "http://localhost:8000/health"]
    interval: 10s
    timeout: 3s
    retries: 5
```

去掉 `profiles: ["app"]`(默认起)。api depends_on parser healthy。

## 7. Makefile

```makefile
run-parser:
	cd ../parser && uvicorn main:app --host 0.0.0.0 --port 8000 --reload
```

## 8. 测试

- parser 服务:`/health` + `/parse`(上传 .md/.pdf 验证)
- Go client:单测(mock HTTP server)
- 上传链路:PDF -> parser -> indexed;parser 不可达 -> failed
- smoke 脚本扩展(10-doc-upload.sh 加 PDF 用例)

## 9. 变更记录

- **2026-07-10**:首版。4 决策确认;unstructured partition.auto;parser 只返回 text。
