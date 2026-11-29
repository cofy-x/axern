export function createSceneGraphics(canvas: HTMLCanvasElement, vertexSource: string, fragmentSource: string) {
  const gl = canvas.getContext('webgl', { alpha: true, antialias: true, premultipliedAlpha: true });
  if (!gl) return null;

  const compile = (type: number, source: string) => {
    const shader = gl.createShader(type);
    if (!shader) return null;
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    if (gl.getShaderParameter(shader, gl.COMPILE_STATUS)) return shader;
    gl.deleteShader(shader);
    return null;
  };

  const vertex = compile(gl.VERTEX_SHADER, vertexSource);
  const fragment = compile(gl.FRAGMENT_SHADER, fragmentSource);
  const program = vertex && fragment ? gl.createProgram() : null;
  if (program && vertex && fragment) {
    gl.attachShader(program, vertex);
    gl.attachShader(program, fragment);
    gl.linkProgram(program);
  }
  if (vertex) gl.deleteShader(vertex);
  if (fragment) gl.deleteShader(fragment);
  if (!program) return null;
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
    gl.deleteProgram(program);
    return null;
  }
  gl.useProgram(program);

  const positionLocation = gl.getAttribLocation(program, 'aPosition');
  const aspectLocation = gl.getUniformLocation(program, 'uAspect');
  const pointSizeLocation = gl.getUniformLocation(program, 'uPointSize');
  const resize = (pointSize: number) => {
    const bounds = canvas.getBoundingClientRect();
    const ratio = Math.min(devicePixelRatio || 1, 1.5);
    const width = Math.max(1, Math.round(bounds.width * ratio));
    const height = Math.max(1, Math.round(bounds.height * ratio));
    if (canvas.width !== width || canvas.height !== height) {
      canvas.width = width;
      canvas.height = height;
    }
    gl.viewport(0, 0, width, height);
    gl.uniform1f(aspectLocation, width / height);
    gl.uniform1f(pointSizeLocation, ratio * pointSize);
  };
  const bind = (buffer: WebGLBuffer) => {
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.enableVertexAttribArray(positionLocation);
    gl.vertexAttribPointer(positionLocation, 3, gl.FLOAT, false, 0, 0);
  };
  const buffers: WebGLBuffer[] = [];
  const makeBuffer = (values: Float32Array) => {
    const buffer = gl.createBuffer();
    if (buffer) {
      buffers.push(buffer);
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      gl.bufferData(gl.ARRAY_BUFFER, values, gl.STATIC_DRAW);
    }
    return { buffer, count: buffer ? values.length / 3 : 0 };
  };
  const dispose = () => {
    buffers.forEach((buffer) => gl.deleteBuffer(buffer));
    gl.useProgram(null);
    gl.deleteProgram(program);
  };
  return { gl, program, makeBuffer, bind, resize, dispose };
}

export function observeSceneFrames(
  target: Element,
  rootMargin: string,
  render: (now: number, reducedMotion: boolean) => void,
) {
  const motion = matchMedia('(prefers-reduced-motion: reduce)');
  let visible = true;
  let frame = 0;
  const paint = (now: number) => {
    frame = 0;
    if (!visible || document.hidden) return;
    render(now, motion.matches);
    if (!motion.matches) frame = requestAnimationFrame(paint);
  };
  const start = () => {
    cancelAnimationFrame(frame);
    frame = visible && !document.hidden ? requestAnimationFrame(paint) : 0;
  };
  const resize = new ResizeObserver(start);
  resize.observe(target);
  const intersection = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    start();
  }, { rootMargin });
  intersection.observe(target);
  document.addEventListener('visibilitychange', start);
  motion.addEventListener('change', start);
  start();
  return {
    start,
    dispose() {
      visible = false;
      cancelAnimationFrame(frame);
      resize.disconnect();
      intersection.disconnect();
      intersection.takeRecords();
      document.removeEventListener('visibilitychange', start);
      motion.removeEventListener('change', start);
    },
  };
}
