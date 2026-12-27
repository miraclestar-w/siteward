export interface ConfigDiffLine { sign: '+' | '-' | ' '; text: string }

export function configDiff(previous: string | undefined, current: string): ConfigDiffLine[] {
  const after = current.split('\n')
  if (previous === undefined || previous === current) return after.map((text) => ({ sign: ' ', text }))
  const before = previous.split('\n')
  // Large changes remain visible without allocating an unbounded quadratic matrix.
  if (before.length * after.length > 1_000_000) return [
    ...before.map((text): ConfigDiffLine => ({ sign: '-', text })),
    ...after.map((text): ConfigDiffLine => ({ sign: '+', text })),
  ]
  const width = after.length + 1
  const lengths = new Uint32Array((before.length + 1) * width)
  for (let i = before.length - 1; i >= 0; i--) for (let j = after.length - 1; j >= 0; j--) {
    lengths[i * width + j] = before[i] === after[j] ? 1 + lengths[(i + 1) * width + j + 1] :
      Math.max(lengths[(i + 1) * width + j], lengths[i * width + j + 1])
  }
  const result: ConfigDiffLine[] = []
  let i = 0, j = 0
  while (i < before.length || j < after.length) {
    if (i < before.length && j < after.length && before[i] === after[j]) {
      result.push({ sign: ' ', text: before[i] }); i++; j++
    } else if (j >= after.length || (i < before.length && lengths[(i + 1) * width + j] >= lengths[i * width + j + 1])) {
      result.push({ sign: '-', text: before[i++] })
    } else result.push({ sign: '+', text: after[j++] })
  }
  return result
}
