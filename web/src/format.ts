// How numbers, sizes and times look on the page.

const whole = new Intl.NumberFormat()

export const count = (n: number) => whole.format(Math.round(n))

export function bytes(n: number): string {
  const units = ['B', 'kB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000
    i++
  }
  return `${i === 0 || n >= 100 ? Math.round(n) : n.toFixed(1)} ${units[i]}`
}

export function percent(part: number, of: number): string {
  if (!of) return '–'
  const p = (part / of) * 100
  return `${p < 10 && p > 0 ? p.toFixed(1) : Math.round(p)}%`
}

export const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

// How long ago, or how long until, in the largest unit that fits.
export function since(iso: string, now = Date.now()): string {
  const s = Math.round((new Date(iso).getTime() - now) / 1000)
  const a = Math.abs(s)
  const rt = new Intl.RelativeTimeFormat([], { numeric: 'auto' })
  if (a < 60) return rt.format(s, 'second')
  if (a < 3600) return rt.format(Math.round(s / 60), 'minute')
  if (a < 86400) return rt.format(Math.round(s / 3600), 'hour')
  return rt.format(Math.round(s / 86400), 'day')
}

// A day as YYYY-MM-DD in UTC, as the statistics have them.
export const day = (d: Date) => d.toISOString().slice(0, 10)
