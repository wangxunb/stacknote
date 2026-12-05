export function formatCount(value: number): string {
  if (value >= 100000) return `${(value / 10000).toFixed(0)}w`
  if (value >= 10000) return `${(value / 10000).toFixed(1)}w`
  return value.toLocaleString('zh-CN')
}

export function formatDate(value?: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' }).format(date).replaceAll('/', '-')
}

export function formatDateTime(value?: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  }).format(date).replaceAll('/', '-')
}

export function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value < 0) return '0 B'
  if (value < 1024) return `${value} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`
  return `${(value / 1024 / 1024 / 1024).toFixed(2)} GB`
}

export function categoryMark(name: string): string {
  const value = name.trim()
  if (value.length <= 2) return value
  return value.slice(-2)
}

export function categoryTone(id: number): 'green' | 'orange' | 'blue' | 'sand' {
  const tones = ['green', 'orange', 'blue', 'sand'] as const
  return tones[Math.abs(id) % tones.length]
}

export function initials(name: string): string {
  const value = name.trim()
  return value ? Array.from(value)[0] ?? '匿' : '匿'
}
