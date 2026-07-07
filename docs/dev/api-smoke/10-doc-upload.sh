#!/usr/bin/env bash
# 上传 Markdown/TXT 文档,同步分段 + embedding 入库。写入 .rag_doc_id。
# 验收:POST 201 status=indexed(同步处理);chunk_count>0;DB 有向量行。
# 前置:.rag_dataset_id(09-dataset-create.sh)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token" >&2; exit 1; }
DSID_FILE="$SMOKE_DIR/.rag_dataset_id"
[[ -f "$DSID_FILE" ]] || { echo "no .rag_dataset_id; run 09 first" >&2; exit 1; }
DSID=$(cat "$DSID_FILE")

# 造测试 MD(退款 + 改密码两段,供检索召回验证)。
MD_FILE="${MD_FILE:-/tmp/hify-rag-smoke.md}"
cat > "$MD_FILE" <<'EOF'
# 退款流程

用户如需退款,请按以下步骤操作:
1. 在订单页面找到对应订单,点击「申请退款」按钮。
2. 填写退款原因,上传相关凭证图片。
3. 客服将在 3 个工作日内审核。
4. 审核通过后,退款将在 7 个工作日内原路退回。

## 退款条件
- 商品未拆封且在 7 天无理由退货期内。
- 质量问题可随时申请,需提供照片证据。

# 密码修改

修改账户密码:登录后进入「账户设置」→「安全」→「修改密码」,输入旧密码与新密码即可。
EOF

section "POST /api/datasets/$DSID/documents (upload MD, 同步 embedding)"
resp=$(curl -sS -X POST "$HIFY_API/api/datasets/$DSID/documents" \
  -H "Authorization: Bearer $token" \
  -F "file=@$MD_FILE")
echo "$resp" | pretty

if command -v jq >/dev/null 2>&1; then
  docid=$(echo "$resp" | jq -r '.id // empty')
  status=$(echo "$resp" | jq -r '.status // empty')
  chunks=$(echo "$resp" | jq -r '.chunk_count // empty')
else
  docid=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
  status=$(echo "$resp" | sed -n 's/.*"status"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)
fi
echo "$docid" > "$SMOKE_DIR/.rag_doc_id"
echo "doc id=$docid status=$status chunk_count=$chunks"

section "GET /api/datasets/$DSID/documents (list)"
curl -sSf "$HIFY_API/api/datasets/$DSID/documents" -H "Authorization: Bearer $token" | pretty

# 不支持文件类型 → 400
section "POST .../documents (upload .pdf → expect 400 unsupported_file_type)"
echo "fake pdf" > /tmp/hify-bad.pdf
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X POST "$HIFY_API/api/datasets/$DSID/documents" \
  -H "Authorization: Bearer $token" -F "file=@/tmp/hify-bad.pdf;type=application/pdf"
