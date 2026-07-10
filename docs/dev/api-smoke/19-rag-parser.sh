#!/usr/bin/env bash
# RAG-002 parser 联调冒烟:md 本地解析 + PDF 走 parser(失败兜底)。
# 前置:01-auth-login.sh + .rag_dataset_id(09)+ parser 服务在跑(make run-parser 或 :8000)。
# 验收:md 上传 indexed;PDF 上传走 parser(成功 indexed 或失败 failed + error_msg 可见)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }
DSID_FILE="$SMOKE_DIR/.rag_dataset_id"
[[ -f "$DSID_FILE" ]] || { echo "no .rag_dataset_id; run 09 first" >&2; exit 1; }
DSID=$(cat "$DSID_FILE")

section "上传 MD(本地直读,不走 parser)"
echo "# parser 测试\n退款流程。" > /tmp/hify-parser-md.md
curl -sS -X POST "$HIFY_API/api/datasets/$DSID/documents" \
  -H "Authorization: Bearer $token" -F "file=@/tmp/hify-parser-md.md" \
  | jq '{status, chunk_count, error_msg}'

section "上传 PDF(走 parser 微服务)"
# 造最小 PDF(若 parser 装全依赖 -> indexed;否则 failed + error_msg)
python3 -c "
pdf = b'%PDF-1.1\n1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>endobj\n4 0 obj<< /Length 44 >>stream\nBT /F1 24 Tf 100 700 Td (Hello PDF refund test) Tj ET\nendstream\nendobj\n5 0 obj<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>endobj\nxref\n0 6\ntrailer<< /Size 6 /Root 1 0 R >>\nstartxref\n0\n%%EOF'
open('/tmp/hify-parser.pdf','wb').write(pdf)
"
curl -sS -X POST "$HIFY_API/api/datasets/$DSID/documents" \
  -H "Authorization: Bearer $token" -F "file=@/tmp/hify-parser.pdf" \
  | jq '{status, chunk_count, error_msg}'
echo ""
echo "(PDF 若 failed = parser 依赖未装全,链路已通;生产 Dockerfile 装全 unstructured[pdf,...] 可解析)"
