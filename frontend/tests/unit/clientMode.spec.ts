import { describe, expect, it } from 'vite-plus/test'
import { resolveClientMode } from '../../config/client-mode'

describe('resolveClientMode', () => {
  it('resolves development and production to wails by default or when explicitly set', () => {
    expect(resolveClientMode({ viteMode: 'development', configuredMode: 'wails' })).toBe('wails')
    expect(resolveClientMode({ viteMode: 'production', configuredMode: 'wails' })).toBe('wails')
    expect(resolveClientMode({ viteMode: 'production', configuredMode: undefined })).toBe('wails')
  })

  it('resolves preview mode only when VITE_LIBRIKIT_CLIENT_MODE=preview is explicitly set', () => {
    expect(resolveClientMode({ viteMode: 'preview', configuredMode: 'preview' })).toBe('preview')
    expect(() => resolveClientMode({ viteMode: 'preview', configuredMode: 'wails' })).toThrow(
      'preview mode requires VITE_LIBRIKIT_CLIENT_MODE=preview',
    )
  })

  it('throws fail-closed error when preview client mode is passed to development or production', () => {
    expect(() => resolveClientMode({ viteMode: 'development', configuredMode: 'preview' })).toThrow(
      'VITE_LIBRIKIT_CLIENT_MODE=preview is only allowed when Vite mode is preview',
    )
    expect(() => resolveClientMode({ viteMode: 'production', configuredMode: 'preview' })).toThrow(
      'VITE_LIBRIKIT_CLIENT_MODE=preview is only allowed when Vite mode is preview',
    )
  })

  it('throws on unsupported client mode value', () => {
    expect(() => resolveClientMode({ viteMode: 'development', configuredMode: 'mock' })).toThrow(
      'Unsupported VITE_LIBRIKIT_CLIENT_MODE: mock',
    )
  })
})
