// API 错误 envelope 的 TypeScript 类型，对应 .claude/error-code-standard.md。
// 后端必须按此结构返回；任何错误响应解析都走此处。
export interface ApiFieldError {
  field: string
  message: string
}

export interface ApiErrorBody {
  code: string
  message: string
  request_id?: string
  field_errors?: ApiFieldError[]
  details?: Record<string, unknown>
}

export interface ApiErrorResponse {
  error: ApiErrorBody
}

// ApiError 是前端统一抛出的错误类型。
// 业务代码 try/catch 时通过 `instanceof ApiError` 拿到 code/status/requestId。
export class ApiError extends Error {
  readonly code: string
  readonly status: number
  readonly requestId?: string
  readonly fieldErrors?: ApiFieldError[]
  readonly details?: Record<string, unknown>

  constructor(args: {
    code: string
    message: string
    status: number
    requestId?: string
    fieldErrors?: ApiFieldError[]
    details?: Record<string, unknown>
  }) {
    super(args.message)
    this.name = 'ApiError'
    this.code = args.code
    this.status = args.status
    this.requestId = args.requestId
    this.fieldErrors = args.fieldErrors
    this.details = args.details
  }
}