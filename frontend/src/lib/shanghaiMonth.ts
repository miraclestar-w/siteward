export function shanghaiMonth(date = new Date()): string {
  const local = new Date(date.getTime() + 8 * 60 * 60 * 1000)
  return `${local.getUTCFullYear()}-${String(local.getUTCMonth() + 1).padStart(2, '0')}`
}
