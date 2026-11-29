export interface UserErrorPayload {
  code: string
  reason?: string
  params?: Record<string, string>
  title?: string
  message?: string
  hint?: string
}

export interface UserNotice extends UserErrorPayload {
  title: string
  hint: string
}
