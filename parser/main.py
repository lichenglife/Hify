"""Hify 文档解析微服务(FastAPI + unstructured)。

对应 CLAUDE.md §3.6。独立进程,解析 PDF/Word/PPT/HTML/邮件等格式为纯文本。
Hify Go 主服务经 HTTP 调用 POST /parse。

启动(本地开发):uvicorn main:app --host 0.0.0.0 --port 8000 --reload
"""
import io
from typing import Any

from fastapi import FastAPI, File, HTTPException, UploadFile
from fastapi.responses import JSONResponse

app = FastAPI(title="hify-parser", version="1.0.0")

# MVP 支持的格式(.doc/.ppt 老格式需 libreoffice,二期)。
SUPPORTED = {".pdf", ".docx", ".pptx", ".html", ".htm", ".txt", ".md", ".eml"}


def _ext(filename: str) -> str:
    """取小写扩展名(含点)。"""
    if "." not in filename:
        return ""
    return "." + filename.rsplit(".", 1)[-1].lower()


def _partition(ext: str, data: bytes, filename: str) -> str:
    """按扩展名解析为纯文本。

    md/txt 本身是纯文本,直接 decode 返回(不走 unstructured,避免 NLTK 模型下载卡住)。
    pdf/docx/pptx/html 才用 unstructured 分区函数(import 延迟到函数内)。
    """
    if ext in (".txt", ".md"):
        return data.decode("utf-8", errors="replace")

    if ext == ".pdf":
        from unstructured.partition.pdf import partition_pdf
        elements = partition_pdf(file=io.BytesIO(data))
    elif ext == ".docx":
        from unstructured.partition.docx import partition_docx
        elements = partition_docx(file=io.BytesIO(data))
    elif ext == ".pptx":
        from unstructured.partition.pptx import partition_pptx
        elements = partition_pptx(file=io.BytesIO(data))
    elif ext in (".html", ".htm"):
        from unstructured.partition.html import partition_html
        elements = partition_html(text=data.decode("utf-8", errors="replace"))
    else:
        raise ValueError(f"unsupported: {ext}")
    return "\n\n".join(str(e) for e in elements)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "hify-parser"}


@app.post("/parse")
async def parse(file: UploadFile = File(...)) -> dict[str, Any]:
    """解析上传文件为纯文本。

    响应 200:{"text": "...", "metadata": {"filename":..., "format":...}}
    错误:400 unsupported_type / 422 parse_failed(空内容或解析异常)
    """
    ext = _ext(file.filename or "")
    if ext not in SUPPORTED:
        raise HTTPException(
            status_code=400,
            detail={"code": "unsupported_type", "error": f"{ext or '(无扩展名)'} not supported"},
        )

    content = await file.read()
    if not content:
        raise HTTPException(
            status_code=422,
            detail={"code": "parse_failed", "error": "empty file"},
        )

    try:
        text = _partition(ext, content, file.filename or "")
    except Exception as e:  # noqa: BLE001 - 解析库异常类型多,统一捕获
        raise HTTPException(
            status_code=422,
            detail={"code": "parse_failed", "error": f"{type(e).__name__}: {e}"},
        ) from e

    if not text.strip():
        raise HTTPException(
            status_code=422,
            detail={"code": "parse_failed", "error": "empty content after parse"},
        )

    return {
        "text": text,
        "metadata": {"filename": file.filename, "format": ext.lstrip(".")},
    }


@app.exception_handler(HTTPException)
async def http_exc_handler(_request: Any, exc: HTTPException) -> JSONResponse:
    """统一错误响应格式(与 Hify 后端 error envelope 对齐)。"""
    detail = exc.detail
    if isinstance(detail, dict):
        return JSONResponse(status_code=exc.status_code, content={"error": detail})
    return JSONResponse(status_code=exc.status_code, content={"error": {"code": "parse_failed", "error": str(detail)}})

