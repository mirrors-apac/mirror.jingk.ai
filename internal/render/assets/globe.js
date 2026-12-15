import * as THREE from "./three.module.js";

const host = document.getElementById("globe");
const dataNode = document.getElementById("globe-data");

if (host && dataNode && supportsWebGL()) {
  try {
    start(JSON.parse(dataNode.textContent));
  } catch (err) {
    host.remove();
  }
}

function supportsWebGL() {
  try {
    const c = document.createElement("canvas");
    return Boolean(c.getContext("webgl2") || c.getContext("webgl"));
  } catch {
    return false;
  }
}

function latLon(lat, lon, r) {
  const phi = (lon + 180) * Math.PI / 180;
  const theta = (90 - lat) * Math.PI / 180;
  return new THREE.Vector3(-r * Math.cos(phi) * Math.sin(theta), r * Math.cos(theta), r * Math.sin(phi) * Math.sin(theta));
}

function glowTexture(inner, outer) {
  const c = document.createElement("canvas");
  c.width = c.height = 128;
  const g = c.getContext("2d");
  const grad = g.createRadialGradient(64, 64, 0, 64, 64, 64);
  grad.addColorStop(0, inner);
  grad.addColorStop(0.25, outer);
  grad.addColorStop(1, "rgba(0,0,0,0)");
  g.fillStyle = grad;
  g.fillRect(0, 0, 128, 128);
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

function starfield(count, radius, size, brightness) {
  const pos = new Float32Array(count * 3);
  const col = new Float32Array(count * 3);
  const tint = [[1, 1, 1], [0.8, 0.88, 1], [1, 0.92, 0.8]];
  for (let i = 0; i < count; i++) {
    const v = new THREE.Vector3().randomDirection().multiplyScalar(radius * (0.8 + Math.random() * 0.4));
    pos.set([v.x, v.y, v.z], i * 3);
    const t = tint[i % 3];
    const b = brightness * (0.35 + Math.random() * 0.65);
    col.set([t[0] * b, t[1] * b, t[2] * b], i * 3);
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.BufferAttribute(pos, 3));
  geo.setAttribute("color", new THREE.BufferAttribute(col, 3));
  return new THREE.Points(geo, new THREE.PointsMaterial({ size, sizeAttenuation: false, vertexColors: true, depthWrite: false }));
}

function start(data) {
  const reduceMotion = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const renderer = new THREE.WebGLRenderer({ antialias: true, powerPreference: "low-power" });
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
  renderer.setClearColor(0x010208, 1);
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  host.appendChild(renderer.domElement);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(30, 1, 0.1, 200);
  let distance = 3.7;
  camera.position.set(0, 0, distance);

  scene.add(starfield(2600, 60, 1.2, 0.8));
  scene.add(starfield(260, 60, 2.2, 1.0));

  const sun = new THREE.Sprite(new THREE.SpriteMaterial({
    map: glowTexture("rgba(255,255,255,1)", "rgba(140,190,255,0.35)"),
    blending: THREE.AdditiveBlending, depthWrite: false, transparent: true,
  }));
  sun.position.set(0.82, 0.74, -0.1);
  sun.scale.setScalar(0.8);
  scene.add(sun);

  const pitch = new THREE.Group();
  const yaw = new THREE.Group();
  scene.add(pitch);
  pitch.add(yaw);

  const sunDir = new THREE.Vector3(0.75, 0.6, -0.3).normalize();
  const earthMap = new THREE.TextureLoader().load("earth-night.jpg", () => host.classList.add("ready"));
  earthMap.colorSpace = THREE.NoColorSpace;
  earthMap.anisotropy = renderer.capabilities.getMaxAnisotropy();
  const heightMap = new THREE.TextureLoader().load("earth-topology.png");
  heightMap.colorSpace = THREE.NoColorSpace;

  const earth = new THREE.Mesh(
    new THREE.SphereGeometry(1, 128, 128),
    new THREE.ShaderMaterial({
      uniforms: {
        map: { value: earthMap },
        heights: { value: heightMap },
        texel: { value: new THREE.Vector2(1 / 2048, 1 / 1024) },
        sunDir: { value: sunDir },
      },
      vertexShader: `
        varying vec2 vUv;
        varying vec3 vNormal;
        varying vec3 vEast;
        varying vec3 vNorth;
        void main() {
          vUv = uv;
          vec3 n = normalize(normal);
          vec3 east = normalize(vec3(n.z, 0.0, -n.x) + vec3(1e-5, 0.0, 0.0));
          vNormal = normalize(normalMatrix * n);
          vEast = normalize(normalMatrix * east);
          vNorth = normalize(normalMatrix * cross(n, east));
          gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
        }`,
      fragmentShader: `
        uniform sampler2D map;
        uniform sampler2D heights;
        uniform vec2 texel;
        uniform vec3 sunDir;
        varying vec2 vUv;
        varying vec3 vNormal;
        varying vec3 vEast;
        varying vec3 vNorth;
        void main() {
          vec3 n = normalize(vNormal);
          float hE = texture2D(heights, vUv + vec2(texel.x, 0.0)).r;
          float hW = texture2D(heights, vUv - vec2(texel.x, 0.0)).r;
          float hN = texture2D(heights, vUv + vec2(0.0, texel.y)).r;
          float hS = texture2D(heights, vUv - vec2(0.0, texel.y)).r;
          float elevation = texture2D(heights, vUv).r;
          vec3 bumped = normalize(n - 5.0 * ((hE - hW) * normalize(vEast) + (hN - hS) * normalize(vNorth)));
          vec3 key = normalize(vec3(-0.45, 0.55, 0.7));
          float relief = (dot(bumped, key) - dot(n, key)) + 1.4 * (dot(bumped, sunDir) - dot(n, sunDir));
          vec3 night = texture2D(map, vUv).rgb;
          float lit = dot(n, sunDir);
          float lights = smoothstep(0.45, -0.05, lit);
          float glow = smoothstep(0.05, 0.38, night.r);
          float core = smoothstep(0.3, 0.75, night.r);
          vec3 city = (vec3(1.0, 0.66, 0.3) * glow * 1.5 + vec3(1.0, 0.92, 0.75) * core * 0.9) * lights;
          float ocean = smoothstep(0.04, 0.22, night.b - night.r);
          float sunlit = smoothstep(-0.2, 0.9, lit);
          vec3 land = vec3(0.11, 0.115, 0.12) * (0.75 + 1.6 * sunlit);
          land *= clamp(1.0 + 4.5 * relief, 0.3, 2.8);
          land += vec3(0.09, 0.08, 0.07) * smoothstep(0.15, 0.75, elevation) * (0.6 + sunlit);
          vec3 sea = vec3(0.008, 0.024, 0.06) + vec3(0.02, 0.05, 0.11) * sunlit;
          vec3 base = mix(land, sea, ocean);
          vec3 day = vec3(0.02, 0.04, 0.08) * sunlit;
          float rim = pow(1.0 - max(dot(n, vec3(0.0, 0.0, 1.0)), 0.0), 3.5);
          vec3 color = base + city + day + rim * vec3(0.15, 0.35, 0.85) * (0.3 + 0.7 * max(lit, 0.0));
          gl_FragColor = vec4(color, 1.0);
        }`,
    }),
  );
  yaw.add(earth);

  const atmosphere = new THREE.Mesh(
    new THREE.SphereGeometry(1.055, 96, 96),
    new THREE.ShaderMaterial({
      uniforms: { sunDir: { value: sunDir } },
      vertexShader: `
        varying vec3 vNormal;
        void main() {
          vNormal = normalize(normalMatrix * normal);
          gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
        }`,
      fragmentShader: `
        uniform vec3 sunDir;
        varying vec3 vNormal;
        void main() {
          vec3 n = normalize(vNormal);
          float glow = pow(max(0.62 - dot(n, vec3(0.0, 0.0, 1.0)), 0.0), 3.0) * 2.4;
          float toward = 0.25 + 1.2 * max(dot(n, sunDir), 0.0);
          gl_FragColor = vec4(vec3(0.3, 0.55, 1.0) * glow * toward, glow);
        }`,
      side: THREE.BackSide,
      blending: THREE.AdditiveBlending,
      transparent: true,
      depthWrite: false,
    }),
  );
  scene.add(atmosphere);

  const warm = new THREE.Color(0xffb84d);
  const glowMap = glowTexture("rgba(255,236,190,1)", "rgba(255,170,60,0.45)");
  const up = new THREE.Vector3(0, 1, 0);
  const markers = [];
  const pulses = [];
  const origin = latLon(data.origin[0], data.origin[1], 1);

  for (const p of data.points) {
    const dir = latLon(p.lat, p.lon, 1);
    const height = 0.02 + 0.2 * p.size;

    const spike = new THREE.Mesh(
      new THREE.CylinderGeometry(0.0015 + 0.002 * p.size, 0.004 + 0.004 * p.size, height, 10, 1, true),
      new THREE.MeshBasicMaterial({ color: warm, transparent: true, opacity: 0.9, blending: THREE.AdditiveBlending, depthWrite: false }),
    );
    spike.position.copy(dir).multiplyScalar(1 + height / 2);
    spike.quaternion.setFromUnitVectors(up, dir);
    yaw.add(spike);

    const glow = new THREE.Sprite(new THREE.SpriteMaterial({ map: glowMap, color: warm, blending: THREE.AdditiveBlending, depthWrite: false, depthTest: false, transparent: true }));
    glow.position.copy(dir).multiplyScalar(1.004);
    const base = 0.05 + 0.16 * p.size;
    glow.scale.setScalar(base);
    yaw.add(glow);

    markers.push({ point: p, dir, spike, glow, base });

    if (dir.distanceTo(origin) < 0.02) continue;
    const lift = 1 + 0.18 * origin.distanceTo(dir);
    const mid = origin.clone().add(dir).normalize().multiplyScalar(lift);
    const curve = new THREE.QuadraticBezierCurve3(origin.clone().multiplyScalar(1.002), mid, dir.clone().multiplyScalar(1.002));
    const arc = new THREE.Line(
      new THREE.BufferGeometry().setFromPoints(curve.getPoints(64)),
      new THREE.LineBasicMaterial({ color: warm, transparent: true, opacity: 0.18 + 0.4 * p.size, blending: THREE.AdditiveBlending, depthWrite: false }),
    );
    yaw.add(arc);

    if (!reduceMotion) {
      const dot = new THREE.Sprite(new THREE.SpriteMaterial({ map: glowMap, color: warm, blending: THREE.AdditiveBlending, depthWrite: false, transparent: true }));
      dot.scale.setScalar(0.035 + 0.03 * p.size);
      yaw.add(dot);
      pulses.push({ curve, dot, t: Math.random(), speed: 0.12 + 0.18 * p.size });
    }
  }

  const outlines = new Map();
  const shapes = new Map();
  const listed = new Set(data.points.map((p) => p.code));
  fetch("borders.json").then((r) => (r.ok ? r.json() : null)).then((all) => {
    if (!all) return;
    for (const code of listed) if (all[code]) shapes.set(code, all[code]);
    const plain = [];
    for (const [code, rings] of Object.entries(all)) {
      const own = listed.has(code) ? [] : plain;
      for (const ring of rings) {
        for (let i = 0; i + 3 < ring.length; i += 2) {
          const a = latLon(ring[i + 1], ring[i], 1.0015);
          const b = latLon(ring[i + 3], ring[i + 2], 1.0015);
          own.push(a.x, a.y, a.z, b.x, b.y, b.z);
        }
      }
      if (own !== plain) {
        const geometry = new THREE.BufferGeometry();
        geometry.setAttribute("position", new THREE.Float32BufferAttribute(own, 3));
        const line = new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ color: warm, transparent: true, opacity: 0.4, blending: THREE.AdditiveBlending, depthWrite: false }));
        yaw.add(line);
        outlines.set(code, line);
      }
    }
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.Float32BufferAttribute(plain, 3));
    yaw.add(new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ color: 0x7d9cd0, transparent: true, opacity: 0.3, blending: THREE.AdditiveBlending, depthWrite: false })));
  }).catch(() => {});

  const view = { yaw: 0, pitch: 0 };
  const lookAt = (lat, lon) => ({
    yaw: Math.PI / 2 - (lon + 180) * Math.PI / 180,
    pitch: THREE.MathUtils.clamp(lat * Math.PI / 180, -1.1, 1.1),
  });
  let total = 0;
  const center = { lat: 0, lon: 0 };
  for (const p of data.points) {
    total += p.size;
    center.lat += p.lat * p.size;
    center.lon += p.lon * p.size;
  }
  const home = total > 0 ? lookAt(center.lat / total, center.lon / total) : lookAt(data.origin[0], data.origin[1]);
  Object.assign(view, home);

  let target = null;
  let velocity = 0;
  let lastInput = -Infinity;
  const pointers = new Map();
  let pinch = 0;
  const canvas = renderer.domElement;

  const contains = (rings, lon, lat) => {
    let inside = false;
    for (const ring of rings) {
      for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) {
        const xi = ring[i], yi = ring[i + 1], xj = ring[j], yj = ring[j + 1];
        if ((yi > lat) !== (yj > lat) && lon < ((xj - xi) * (lat - yi)) / (yj - yi) + xi) inside = !inside;
      }
    }
    return inside;
  };

  const nearest = (clientX, clientY) => {
    const rect = canvas.getBoundingClientRect();
    const ndc = new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1);
    const ray = new THREE.Raycaster();
    ray.setFromCamera(ndc, camera);
    const hit = ray.intersectObject(earth)[0];
    if (!hit) return null;
    const local = yaw.worldToLocal(hit.point.clone()).normalize();
    const lat = 90 - (Math.acos(THREE.MathUtils.clamp(local.y, -1, 1)) * 180) / Math.PI;
    let lon = (Math.atan2(local.z, -local.x) * 180) / Math.PI - 180;
    if (lon < -180) lon += 360;

    for (const m of markers) {
      const rings = shapes.get(m.point.code);
      if (rings && contains(rings, lon, lat)) return m;
    }
    let best = null;
    let bestAngle = 0.02;
    for (const m of markers) {
      const angle = local.angleTo(m.dir);
      if (angle < bestAngle) {
        best = m;
        bestAngle = angle;
      }
    }
    return best;
  };

  const tip = document.getElementById("tip");
  let lit = null;
  const highlight = (code) => {
    if (code === lit) return;
    if (lit) document.querySelectorAll('[data-code="' + lit + '"]').forEach((n) => n.classList.remove("hl"));
    lit = code;
    if (lit) document.querySelectorAll('[data-code="' + lit + '"]').forEach((n) => n.classList.add("hl"));
  };

  canvas.addEventListener("pointerdown", (e) => {
    canvas.setPointerCapture(e.pointerId);
    pointers.set(e.pointerId, [e.clientX, e.clientY]);
    canvas.classList.add("dragging");
    target = null;
    velocity = 0;
    lastInput = performance.now();
    if (pointers.size === 2) {
      const [a, b] = [...pointers.values()];
      pinch = Math.hypot(a[0] - b[0], a[1] - b[1]);
    }
  });
  canvas.addEventListener("pointermove", (e) => {
    if (!pointers.has(e.pointerId)) {
      const m = nearest(e.clientX, e.clientY);
      highlight(m ? m.point.code : null);
      if (m && tip) {
        tip.textContent = m.point.tip;
        tip.style.left = Math.min(e.clientX + 14, innerWidth - tip.offsetWidth - 8) + "px";
        tip.style.top = e.clientY + 16 + "px";
        tip.style.opacity = 1;
      } else if (tip) {
        tip.style.opacity = 0;
      }
      return;
    }
    const prev = pointers.get(e.pointerId);
    pointers.set(e.pointerId, [e.clientX, e.clientY]);
    lastInput = performance.now();
    if (pointers.size === 1) {
      const rect = canvas.getBoundingClientRect();
      const scale = (2.4 / rect.height) * (distance / 3.7);
      const dx = (e.clientX - prev[0]) * scale;
      view.yaw += dx;
      view.pitch = THREE.MathUtils.clamp(view.pitch + (e.clientY - prev[1]) * scale, -1.2, 1.2);
      velocity = dx;
      return;
    }
    const [a, b] = [...pointers.values()];
    const d = Math.hypot(a[0] - b[0], a[1] - b[1]);
    if (pinch && d) distance = THREE.MathUtils.clamp(distance * (pinch / d), 1.9, 7);
    pinch = d;
  });
  const release = (e) => {
    pointers.delete(e.pointerId);
    pinch = 0;
    if (!pointers.size) canvas.classList.remove("dragging");
  };
  canvas.addEventListener("pointerup", release);
  canvas.addEventListener("pointercancel", release);
  canvas.addEventListener("pointerleave", () => {
    highlight(null);
    if (tip) tip.style.opacity = 0;
  });
  canvas.addEventListener("wheel", (e) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    lastInput = performance.now();
    distance = THREE.MathUtils.clamp(distance * Math.exp(e.deltaY * 0.01), 1.9, 7);
  }, { passive: false });

  document.querySelectorAll("tr[data-code]").forEach((row) => {
    const m = markers.find((x) => x.point.code === row.dataset.code);
    if (!m) return;
    row.addEventListener("pointerenter", () => highlight(m.point.code));
    row.addEventListener("pointerleave", () => highlight(null));
    row.addEventListener("click", () => {
      target = lookAt(m.point.lat, m.point.lon);
      lastInput = performance.now();
      host.scrollIntoView({ behavior: reduceMotion ? "auto" : "smooth", block: "center" });
    });
  });
  const reset = document.getElementById("globe-reset");
  if (reset) reset.addEventListener("click", () => {
    target = { ...home };
    distance = 3.7;
    lastInput = performance.now();
  });

  const fit = () => {
    const w = canvas.clientWidth;
    const h = canvas.clientHeight;
    const ratio = renderer.getPixelRatio();
    if (!w || !h || (canvas.width === Math.round(w * ratio) && canvas.height === Math.round(h * ratio))) return;
    renderer.setSize(w, h, false);
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
  };

  let visible = true;
  new IntersectionObserver((entries) => { visible = entries[0].isIntersecting; }).observe(host);

  const timer = new THREE.Timer();
  const frame = () => {
    requestAnimationFrame(frame);
    timer.update();
    const dt = Math.min(timer.getDelta(), 0.05);
    if (!visible || document.hidden) return;
    fit();
    const now = performance.now();

    if (target) {
      const k = 1 - Math.pow(0.0015, dt);
      let dy = target.yaw - view.yaw;
      dy = Math.atan2(Math.sin(dy), Math.cos(dy));
      view.yaw += dy * k;
      view.pitch += (target.pitch - view.pitch) * k;
      if (Math.abs(dy) < 0.002 && Math.abs(target.pitch - view.pitch) < 0.002) target = null;
    } else if (!pointers.size) {
      view.yaw += velocity;
      velocity *= Math.pow(0.02, dt);
      if (!reduceMotion && now - lastInput > 4000) view.yaw += dt * 0.05;
    }

    yaw.rotation.y = view.yaw;
    pitch.rotation.x = view.pitch;
    camera.position.z += (distance - camera.position.z) * (1 - Math.pow(0.001, dt));

    const t = timer.getElapsed();
    yaw.updateMatrixWorld();
    const eye = camera.position.clone().normalize();
    for (const m of markers) {
      const on = m.point.code === lit;
      const facing = m.dir.clone().transformDirection(yaw.matrixWorld).dot(eye);
      m.glow.material.opacity = THREE.MathUtils.smoothstep(facing, 0.05, 0.3);
      m.glow.scale.setScalar(m.base * (on ? 1.8 : 1 + 0.06 * Math.sin(t * 2 + m.dir.x * 9)));
      m.spike.material.opacity = on ? 1 : 0.85;
    }
    for (const [code, line] of outlines) line.material.opacity = code === lit ? 1 : 0.4;
    for (const p of pulses) {
      p.t = (p.t + dt * p.speed) % 1;
      p.dot.position.copy(p.curve.getPoint(p.t));
      p.dot.material.opacity = Math.sin(p.t * Math.PI);
    }
    renderer.render(scene, camera);
  };

  host.closest("section")?.classList.add("globe-on");
  frame();
}
