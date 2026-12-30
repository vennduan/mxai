<template>
  <div class="relative h-full w-full">
    <canvas
      ref="canvasRef"
      data-hero-scene
      class="absolute inset-0 h-full w-full"
      aria-hidden="true"
    ></canvas>
  </div>
</template>

<script setup lang="ts">
// §S-HOMEHERO H1：首页 hero 的建模动画画布。零依赖原生 WebGL（着色器与矩阵手写），
// rAF 驱动；WebGL 不可用时降级 2D Canvas 绘制旋转线框。prefers-reduced-motion 只画一帧。
import { onMounted, onUnmounted, ref } from 'vue'

const canvasRef = ref<HTMLCanvasElement | null>(null)

let rafId = 0
let resizeObserver: ResizeObserver | null = null
let mediaQuery: MediaQueryList | null = null
let teardown: (() => void) | null = null

const VERTEX_SHADER = `
attribute vec3 aPos;
uniform mat4 uModel;
uniform mat4 uViewProj;
uniform vec3 uColor;
uniform float uAlpha;
varying vec3 vColor;
varying float vAlpha;
void main() {
  vColor = uColor;
  vAlpha = uAlpha;
  gl_Position = uViewProj * uModel * vec4(aPos, 1.0);
}
`

const FRAGMENT_SHADER = `
precision mediump float;
varying vec3 vColor;
varying float vAlpha;
void main() {
  gl_FragColor = vec4(vColor, vAlpha);
}
`

// ---------- 4x4 矩阵（列主序） ----------
type Mat4 = Float32Array

const identity = (): Mat4 => {
  const m = new Float32Array(16)
  m[0] = m[5] = m[10] = m[15] = 1
  return m
}

const multiply = (a: Mat4, b: Mat4): Mat4 => {
  const out = new Float32Array(16)
  for (let col = 0; col < 4; col++) {
    for (let row = 0; row < 4; row++) {
      let sum = 0
      for (let k = 0; k < 4; k++) sum += (a[k * 4 + row] ?? 0) * (b[col * 4 + k] ?? 0)
      out[col * 4 + row] = sum
    }
  }
  return out
}

const rotationX = (angle: number): Mat4 => {
  const m = identity()
  const c = Math.cos(angle)
  const s = Math.sin(angle)
  m[5] = c
  m[6] = s
  m[9] = -s
  m[10] = c
  return m
}

const rotationY = (angle: number): Mat4 => {
  const m = identity()
  const c = Math.cos(angle)
  const s = Math.sin(angle)
  m[0] = c
  m[2] = -s
  m[8] = s
  m[10] = c
  return m
}

const perspective = (fovRad: number, aspect: number, near: number, far: number): Mat4 => {
  const f = 1 / Math.tan(fovRad / 2)
  const m = new Float32Array(16)
  m[0] = f / aspect
  m[5] = f
  m[10] = (far + near) / (near - far)
  m[11] = -1
  m[14] = (2 * far * near) / (near - far)
  return m
}

const translation = (x: number, y: number, z: number): Mat4 => {
  const m = identity()
  m[12] = x
  m[13] = y
  m[14] = z
  return m
}

// ---------- 几何：二十面体（面填充 + 线框） ----------
type Vec3 = [number, number, number]

const buildIcosahedron = () => {
  const t = (1 + Math.sqrt(5)) / 2
  const raw: Vec3[] = [
    [-1, t, 0], [1, t, 0], [-1, -t, 0], [1, -t, 0],
    [0, -1, t], [0, 1, t], [0, -1, -t], [0, 1, -t],
    [t, 0, -1], [t, 0, 1], [-t, 0, -1], [-t, 0, 1],
  ]
  const verts: Vec3[] = raw.map(([x, y, z]) => {
    const len = Math.hypot(x, y, z)
    return [x / len, y / len, z / len]
  })
  const faces: Array<[number, number, number]> = [
    [0, 11, 5], [0, 5, 1], [0, 1, 7], [0, 7, 10], [0, 10, 11],
    [1, 5, 9], [5, 11, 4], [11, 10, 2], [10, 7, 6], [7, 1, 8],
    [3, 9, 4], [3, 4, 2], [3, 2, 6], [3, 6, 8], [3, 8, 9],
    [4, 9, 5], [2, 4, 11], [6, 2, 10], [8, 6, 7], [9, 8, 1],
  ]
  const triangleData = new Float32Array(faces.length * 9)
  const lineData = new Float32Array(faces.length * 6)
  faces.forEach((face, i) => {
    face.forEach((vi, j) => {
      triangleData.set(verts[vi] ?? [0, 0, 0], i * 9 + j * 3)
    })
    lineData.set(verts[face[0]] ?? [0, 0, 0], i * 6)
    lineData.set(verts[face[1]] ?? [0, 0, 0], i * 6 + 3)
  })
  return { triangleData, lineData }
}

const buildWireCube = () => {
  const c = 0.55
  const corners: Vec3[] = []
  for (const x of [-c, c]) for (const y of [-c, c]) for (const z of [-c, c]) corners.push([x, y, z])
  const edges: Array<[number, number]> = []
  for (let i = 0; i < 8; i++) {
    for (let j = i + 1; j < 8; j++) {
      const ci = corners[i] ?? [0, 0, 0]
      const cj = corners[j] ?? [0, 0, 0]
      let diff = 0
      for (let k = 0; k < 3; k++) if (ci[k] !== cj[k]) diff++
      if (diff === 1) edges.push([i, j])
    }
  }
  const data = new Float32Array(edges.length * 6)
  edges.forEach(([a, b], i) => {
    data.set(corners[a] ?? [0, 0, 0], i * 6)
    data.set(corners[b] ?? [0, 0, 0], i * 6 + 3)
  })
  return data
}

const compileShader = (gl: WebGLRenderingContext, type: number, source: string) => {
  const shader = gl.createShader(type)
  if (!shader) return null
  gl.shaderSource(shader, source)
  gl.compileShader(shader)
  if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    gl.deleteShader(shader)
    return null
  }
  return shader
}

const resizeCanvas = (canvas: HTMLCanvasElement) => {
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  const rect = canvas.getBoundingClientRect()
  const width = Math.max(1, Math.round(rect.width * dpr))
  const height = Math.max(1, Math.round(rect.height * dpr))
  if (canvas.width !== width || canvas.height !== height) {
    canvas.width = width
    canvas.height = height
  }
  return dpr
}

// ---------- WebGL 路径 ----------
const setupWebGL = (canvas: HTMLCanvasElement): ((time: number) => void) | null => {
  // preserveDrawingBuffer：让 toDataURL 随时能读到当前帧（§S-HOMEHERO J2 运行时判据）
  const attrs: WebGLContextAttributes = { alpha: true, antialias: true, preserveDrawingBuffer: true }
  const gl = (canvas.getContext('webgl2', attrs) ||
    canvas.getContext('webgl', attrs)) as WebGLRenderingContext | null
  if (!gl) return null

  const vs = compileShader(gl, gl.VERTEX_SHADER, VERTEX_SHADER)
  const fs = compileShader(gl, gl.FRAGMENT_SHADER, FRAGMENT_SHADER)
  if (!vs || !fs) return null
  const program = gl.createProgram()
  if (!program) return null
  gl.attachShader(program, vs)
  gl.attachShader(program, fs)
  gl.linkProgram(program)
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null
  gl.useProgram(program)

  const aPos = gl.getAttribLocation(program, 'aPos')
  const uModel = gl.getUniformLocation(program, 'uModel')
  const uViewProj = gl.getUniformLocation(program, 'uViewProj')
  const uColor = gl.getUniformLocation(program, 'uColor')
  const uAlpha = gl.getUniformLocation(program, 'uAlpha')

  const { triangleData, lineData } = buildIcosahedron()
  const cubeData = buildWireCube()

  const makeBuffer = (data: Float32Array) => {
    const buffer = gl.createBuffer()
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW)
    return buffer
  }
  const triBuffer = makeBuffer(triangleData)
  const lineBuffer = makeBuffer(lineData)
  const cubeBuffer = makeBuffer(cubeData)

  gl.enable(gl.DEPTH_TEST)
  gl.enable(gl.BLEND)
  gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
  gl.clearColor(0, 0, 0, 0)

  const draw = (buffer: WebGLBuffer | null, mode: number, count: number, model: Mat4, viewProj: Mat4, color: number[], alpha: number) => {
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
    gl.enableVertexAttribArray(aPos)
    gl.vertexAttribPointer(aPos, 3, gl.FLOAT, false, 0, 0)
    gl.uniformMatrix4fv(uModel, false, model)
    gl.uniformMatrix4fv(uViewProj, false, viewProj)
    gl.uniform3fv(uColor, color)
    gl.uniform1f(uAlpha, alpha)
    gl.drawArrays(mode, 0, count)
  }

  const frame = (time: number) => {
    const dpr = resizeCanvas(canvas)
    const w = canvas.width
    const h = canvas.height
    gl.viewport(0, 0, w, h)
    gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)

    const t = time * 0.0006
    const viewProj = multiply(perspective((50 * Math.PI) / 180, w / Math.max(1, h), 0.1, 50), translation(0, 0, -3.6))
    const model = multiply(rotationY(t), rotationX(t * 0.7 + 0.4))
    const cubeModel = multiply(translation(0.0, 0.0, 0.0), multiply(rotationY(-t * 1.4), rotationX(t * 0.9)))

    // 面：半透明薄荷色
    draw(triBuffer, gl.TRIANGLES, triangleData.length / 3, model, viewProj, [0.34, 0.9, 0.78], 0.16)
    // 线框：不写深度，叠在面上
    gl.depthMask(false)
    draw(lineBuffer, gl.LINES, lineData.length / 3, model, viewProj, [0.55, 1.0, 0.9], 0.95)
    draw(cubeBuffer, gl.LINES, cubeData.length / 3, cubeModel, viewProj, [0.9, 0.95, 1.0], 0.55)
    gl.depthMask(true)
    void dpr
  }

  const teardownGL = () => {
    gl.deleteBuffer(triBuffer)
    gl.deleteBuffer(lineBuffer)
    gl.deleteBuffer(cubeBuffer)
    gl.deleteProgram(program)
    gl.deleteShader(vs)
    gl.deleteShader(fs)
    const lose = gl.getExtension('WEBGL_lose_context')
    lose?.loseContext()
  }

  return Object.assign(frame, { teardown: teardownGL }) as ((time: number) => void) & { teardown: () => void }
}

// ---------- 2D 降级路径 ----------
const setup2D = (canvas: HTMLCanvasElement): ((time: number) => void) | null => {
  const ctx = canvas.getContext('2d')
  if (!ctx) return null
  const t0 = (1 + Math.sqrt(5)) / 2
  const verts: Vec3[] = [
    [-1, t0, 0], [1, t0, 0], [-1, -t0, 0], [1, -t0, 0],
    [0, -1, t0], [0, 1, t0], [0, -1, -t0], [0, 1, -t0],
    [t0, 0, -1], [t0, 0, 1], [-t0, 0, -1], [-t0, 0, 1],
  ]
  const edges: Array<[number, number]> = []
  verts.forEach((a, i) => {
    verts.forEach((b, j) => {
      if (j <= i) return
      const d = Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2])
      if (d < 2.1) edges.push([i, j])
    })
  })
  const project = (p: Vec3, ax: number, ay: number): Vec3 => {
    const [x, y, z] = p
    // rotX
    const y1 = y * Math.cos(ax) - z * Math.sin(ax)
    const z1 = y * Math.sin(ax) + z * Math.cos(ax)
    // rotY
    const x2 = x * Math.cos(ay) + z1 * Math.sin(ay)
    const z2 = -x * Math.sin(ay) + z1 * Math.cos(ay)
    const scale = 1.8 / (z2 + 3.4)
    return [
      canvas.width / 2 + x2 * scale * canvas.height * 0.5,
      canvas.height / 2 - y1 * scale * canvas.height * 0.5,
      z2,
    ]
  }
  return (time: number) => {
    const dpr = resizeCanvas(canvas)
    ctx.setTransform(1, 0, 0, 1, 0, 0)
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    const t = time * 0.0006
    ctx.lineWidth = Math.max(1, dpr * 1.2)
    for (const [a, b] of edges) {
      const pa = project(verts[a] ?? [0, 0, 0], t * 0.7 + 0.4, t)
      const pb = project(verts[b] ?? [0, 0, 0], t * 0.7 + 0.4, t)
      const depth = Math.min(1, Math.max(0.25, 1 - (pa[2] + 1.6) / 3.2))
      ctx.strokeStyle = `rgba(87, 229, 199, ${0.35 + depth * 0.6})`
      ctx.beginPath()
      ctx.moveTo(pa[0], pa[1])
      ctx.lineTo(pb[0], pb[1])
      ctx.stroke()
    }
  }
}

onMounted(() => {
  const canvas = canvasRef.value
  if (!canvas) return

  const glFrame = setupWebGL(canvas)
  const frame2d = glFrame ? null : setup2D(canvas)
  const render = glFrame || frame2d
  if (!render) return

  const drawFrame = (time: number) => render(time)

  mediaQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
  let stopped = false
  let start = 0

  const loop = (time: number) => {
    if (stopped) return
    if (!start) start = time
    drawFrame(time - start)
    rafId = window.requestAnimationFrame(loop)
  }

  const startLoop = () => {
    if (stopped) return
    cancelAnimationFrame(rafId)
    if (mediaQuery?.matches) {
      drawFrame(0)
      return
    }
    rafId = window.requestAnimationFrame(loop)
  }

  resizeObserver = new ResizeObserver(() => drawFrame(performance.now()))
  resizeObserver.observe(canvas)
  mediaQuery.addEventListener?.('change', startLoop)
  startLoop()

  teardown = () => {
    stopped = true
    cancelAnimationFrame(rafId)
    resizeObserver?.disconnect()
    mediaQuery?.removeEventListener?.('change', startLoop)
    if (glFrame && 'teardown' in glFrame) (glFrame as unknown as { teardown: () => void }).teardown()
  }
})

onUnmounted(() => {
  cancelAnimationFrame(rafId)
  teardown?.()
  teardown = null
})
</script>
