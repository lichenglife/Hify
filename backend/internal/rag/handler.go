package rag

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID。
// rag 域禁止 import user(架构矩阵 §12),由 router.go 注入 user.CurrentUserID。
type UserIDGetter func(c *gin.Context) (int64, bool)

// IsAdmin 判断当前用户是否管理员。由 router.go 注入(封装 user.CurrentUserRole)。
type IsAdmin func(c *gin.Context) bool

// Handler 注册 rag 域路由(契约 docs/dev/stage0-api-contracts.md §7)。
// 鉴权(auth 守卫)由 router.go 在外层装配,handler 不 import 任何鉴权包。
type Handler struct {
	svc     *Service
	userID  UserIDGetter
	isAdmin IsAdmin
}

// HandlerOption 是 NewHandler 的可选项。
type HandlerOption func(*Handler)

// WithUserIDGetter 注入当前用户 ID 提取器(router.go 传 user.CurrentUserID)。
func WithUserIDGetter(fn UserIDGetter) HandlerOption {
	return func(h *Handler) { h.userID = fn }
}

// WithIsAdmin 注入管理员判定器(router.go 传封装 user.CurrentUserRole 的闭包)。
func WithIsAdmin(fn IsAdmin) HandlerOption {
	return func(h *Handler) { h.isAdmin = fn }
}

func NewHandler(svc *Service, opts ...HandlerOption) *Handler {
	h := &Handler{svc: svc}
	for _, o := range opts {
		o(h)
	}
	return h
}

// Register 在 auth 保护的路由组上注册 rag 域路由。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/datasets", h.listDatasets)
	rg.POST("/datasets", h.createDataset)
	rg.GET("/datasets/:id", h.getDataset)
	rg.PATCH("/datasets/:id", h.updateDataset)
	rg.DELETE("/datasets/:id", h.deleteDataset)
	rg.GET("/datasets/:id/documents", h.listDocuments)
	rg.POST("/datasets/:id/documents", h.uploadDocument)
	rg.DELETE("/datasets/:id/documents/:doc_id", h.deleteDocument)
	rg.POST("/datasets/:id/retrieval-test", h.retrievalTest)
}

// ── datasets ─────────────────────────────────────────────────────

func (h *Handler) createDataset(c *gin.Context) {
	var req CreateDatasetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	d, err := h.svc.CreateDataset(c.Request.Context(), uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toDatasetResp(d, "", 0))
}

func (h *Handler) listDatasets(c *gin.Context) {
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	_ = uid // MVP-RAG-001:所有人可读,不按 owner 过滤;保留鉴权(需登录)
	items, err := h.svc.ListDatasets(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, DatasetListResp{Items: items})
}

func (h *Handler) getDataset(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	resp, err := h.svc.GetDataset(c.Request.Context(), id, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) updateDataset(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateDatasetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	d, err := h.svc.UpdateDataset(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 补 model_name + doc_count(UpdateDataset 只返回 model,响应需完整)
	modelName := ""
	if name, err := h.svc.ResolveModelName(c.Request.Context(), d.EmbeddingModelID); err == nil {
		modelName = name
	}
	docCount, _ := h.svc.CountDocuments(c.Request.Context(), id)
	c.JSON(http.StatusOK, toDatasetResp(d, modelName, docCount))
}

func (h *Handler) deleteDataset(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	if err := h.svc.DeleteDataset(c.Request.Context(), id, uid, h.isAdminSafe(c)); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ── documents ────────────────────────────────────────────────────

func (h *Handler) listDocuments(c *gin.Context) {
	datasetID, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	docs, err := h.svc.ListDocuments(c.Request.Context(), datasetID, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	items := make([]DocumentResp, 0, len(docs))
	for i := range docs {
		items = append(items, toDocumentResp(&docs[i]))
	}
	c.JSON(http.StatusOK, DocumentListResp{Items: items})
}

// maxUploadBytes 单文件硬上限(50MB,契约 §7)。MaxBytesReader 在 FormFile 前生效。
const maxUploadBytes = 50 * 1024 * 1024

func (h *Handler) uploadDocument(c *gin.Context) {
	datasetID, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	// 硬上限:超 50MB → 413(payload_too_large)。在 FormFile 解析前包 body。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		// 区分超大与其他解析错误。
		if isMaxBytesError(err) {
			httpx.WriteError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "file exceeds 50MB")
			return
		}
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "missing file field: "+err.Error())
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "open file: "+err.Error())
		return
	}
	defer file.Close()

	doc, err := h.svc.UploadDocument(c.Request.Context(), datasetID, uid, h.isAdminSafe(c),
		fileHeader.Filename, fileHeader.Size, file)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 同步处理:成功 indexed / 失败 failed,均返回 201(契约:失败为 failed 状态,非 HTTP 错误)。
	c.JSON(http.StatusCreated, toDocumentResp(doc))
}

func (h *Handler) deleteDocument(c *gin.Context) {
	datasetID, ok := parseID(c, "id")
	if !ok {
		return
	}
	docID, ok := parseID(c, "doc_id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	if err := h.svc.DeleteDocument(c.Request.Context(), datasetID, docID, uid, h.isAdminSafe(c)); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// retrievalTest 检索调试(MVP-RAG-004):owner/admin 输入 query 看命中 chunk。
func (h *Handler) retrievalTest(c *gin.Context) {
	datasetID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req RetrievalTestReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	chunks, err := h.svc.RetrievalTest(c.Request.Context(), datasetID, req.Query, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	hits := make([]RetrievalHitResp, len(chunks))
	for i, ch := range chunks {
		hits[i] = RetrievalHitResp{
			DocumentID: ch.DocumentID,
			DatasetID:  ch.DatasetID,
			Content:    ch.Content,
			Score:      ch.Score,
			Filename:   ch.Filename,
		}
	}
	c.JSON(http.StatusOK, RetrievalTestResp{Hits: hits})
}

// ── 辅助 ─────────────────────────────────────────────────────────

func (h *Handler) currentUserID(c *gin.Context) (int64, bool) {
	if h.userID == nil {
		return 0, false
	}
	return h.userID(c)
}

func (h *Handler) isAdminSafe(c *gin.Context) bool {
	if h.isAdmin == nil {
		return false
	}
	return h.isAdmin(c)
}

// parseID 解析路由参数为 int64,失败写 400。
func parseID(c *gin.Context, key string) (int64, bool) {
	raw := c.Param(key)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid id: "+raw)
		return 0, false
	}
	return v, true
}

// isMaxBytesError 判断是否为 MaxBytesReader 触发的超限错误。
func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// writeErr 把域 sentinel 错误映射为统一错误响应。
// errors.Is 链式匹配,不靠字符串(.claude/code-organization.md §5)。
func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrDatasetNotFound):
		httpx.WriteError(c, http.StatusNotFound, "dataset_not_found", err.Error())
	case errors.Is(err, ErrDocumentNotFound):
		httpx.WriteError(c, http.StatusNotFound, "document_not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrUnsupportedFileType):
		httpx.WriteError(c, http.StatusBadRequest, "unsupported_file_type", err.Error())
	case errors.Is(err, ErrFileTooLarge):
		httpx.WriteError(c, http.StatusRequestEntityTooLarge, "payload_too_large", err.Error())
	case errors.Is(err, llm.ErrResolveModelNotFound):
		httpx.WriteError(c, http.StatusNotFound, "model_not_found", err.Error())
	case errors.Is(err, llm.ErrResolveModelNotEmbedding):
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	case errors.Is(err, llm.ErrResolveModelDisabled), errors.Is(err, llm.ErrResolveProviderDisabled):
		httpx.WriteError(c, http.StatusServiceUnavailable, "embedding_unavailable", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
