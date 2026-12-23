import { describe, expect, it } from 'vitest'
import { generateQrMatrix, renderQrSvg } from './qrcode'

describe('qrcode generator', () => {
  it('generates valid version 1-10 matrices with finder patterns', () => {
    const shortUrl = 'http://10.0.0.1/r'
    const m1 = generateQrMatrix(shortUrl)
    expect(m1.length).toBe(25) // Version 2 (17 bytes > V1 14-byte M capacity)
    expect(m1[0].length).toBe(25)
    // Top-left 7x7 finder outer ring + 3x3 center
    expect(m1[0][0]).toBe(true)
    expect(m1[0][6]).toBe(true)
    expect(m1[6][0]).toBe(true)
    expect(m1[1][1]).toBe(false)
    expect(m1[3][3]).toBe(true)
    // Dark module at (size - 8, 8)
    expect(m1[m1.length - 8][8]).toBe(true)
  })

  it('handles deep-link room/rack/device URLs and outputs crisp SVG', () => {
    const deepUrl = 'https://siteward.example.com/rooms/loc-bj-01?rack=rk-a01&device=dev-sw-core-01'
    const svg = renderQrSvg(deepUrl)
    expect(svg).toContain('<svg ')
    expect(svg).toContain('shape-rendering="crispEdges"')
    expect(svg).toContain('<path d="M')
    expect(svg).toContain('</svg>')
  })

  it('throws cleanly on oversized payloads', () => {
    expect(() => generateQrMatrix('x'.repeat(250))).toThrow(/too long/i)
  })
})
