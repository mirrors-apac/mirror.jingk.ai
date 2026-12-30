import * as THREE from "./three.module.js";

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


const SINGAPORE = { lat: 1.345, lon: 103.835 };
const RESTING = { lat: 27, lon: 66 };
const NEAR_FACTOR = 0.2;
const PIXEL_BUDGET = 3.6e6;
const HALF_FOV = Math.tan(15 * Math.PI / 180);
const { clamp, lerp, smoothstep } = THREE.MathUtils;

const facing = ({ lat, lon }) => ({
  yaw: Math.PI / 2 - (lon + 180) * Math.PI / 180,
  pitch: clamp(lat * Math.PI / 180, -1.1, 1.1),
});

const turn = (from, to) => Math.atan2(Math.sin(to - from), Math.cos(to - from));

const additive = (options) => ({ blending: THREE.AdditiveBlending, depthWrite: false, transparent: true, ...options });

class City {
  constructor(roads) {
    this.group = new THREE.Group();
    this.roads = roads;
    this.layers = [];
  }

  async build() {
    const { roads } = this;
    const layers = [
      () => this.ribbon(roads.major, 0.0000095, 0xffa03a, 0.62),
      () => this.ribbon(roads.main, 0.0000045, 0xff9330, 0.42),
      () => this.lines(roads.minor, 0xff9a3c, 0.42),
      () => this.lines(roads.local, 0xd98a45, 0.24),
      () => this.lines(roads.coast, 0x7fb2ff, 0.75),
    ];
    for (const make of layers) {
      await new Promise(requestAnimationFrame);
      const layer = make();
      this.layers.push(layer);
      this.group.add(layer.mesh);
    }
  }

  *segments(ways) {
    for (const way of ways) {
      let x = 0, y = 0, last = null;
      for (let i = 0; i < way.length; i += 2) {
        x += way[i];
        y += way[i + 1];
        const point = latLon(this.roads.south + y / this.roads.scale, this.roads.west + x / this.roads.scale, 1.0003);
        if (last) yield [last, point];
        last = point;
      }
    }
  }

  lines(ways, color, strength) {
    const at = [];
    for (const [a, b] of this.segments(ways)) at.push(a.x, a.y, a.z, b.x, b.y, b.z);
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.Float32BufferAttribute(at, 3));
    return { mesh: new THREE.LineSegments(geometry, new THREE.LineBasicMaterial(additive({ color }))), strength };
  }

  ribbon(ways, half, color, strength) {
    const at = [];
    const side = new THREE.Vector3();
    for (const [a, b] of this.segments(ways)) {
      side.subVectors(b, a).cross(a).setLength(half);
      const p = [a.clone().add(side), a.clone().sub(side), b.clone().add(side), b.clone().sub(side)];
      for (const i of [0, 1, 2, 2, 1, 3]) at.push(p[i].x, p[i].y, p[i].z);
    }
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.Float32BufferAttribute(at, 3));
    return { mesh: new THREE.Mesh(geometry, new THREE.MeshBasicMaterial(additive({ color, side: THREE.DoubleSide }))), strength };
  }

  show(altitude) {
    const fade = (1 - smoothstep(altitude, 0.12, 0.7)) * Math.pow(clamp(0.05 / altitude, 0, 1), 0.5);
    this.group.visible = fade > 0.003;
    for (const layer of this.layers) layer.mesh.material.opacity = layer.strength * fade;
  }
}

class Traffic {
  constructor(data, still) {
    this.group = new THREE.Group();
    this.markers = [];
    this.pulses = [];
    const warm = new THREE.Color(0xffb84d);
    const glowMap = glowTexture("rgba(255,236,190,1)", "rgba(255,170,60,0.45)");
    const origin = latLon(data.origin[0], data.origin[1], 1);
    for (const p of data.points) {
      const dir = latLon(p.lat, p.lon, 1);
      const height = 0.02 + 0.2 * p.size;
      const spike = new THREE.Mesh(
        new THREE.CylinderGeometry(0.0015 + 0.002 * p.size, 0.004 + 0.004 * p.size, height, 10, 1, true),
        new THREE.MeshBasicMaterial(additive({ color: warm })),
      );
      spike.position.copy(dir).multiplyScalar(1 + height / 2);
      spike.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), dir);
      const glow = new THREE.Sprite(new THREE.SpriteMaterial(additive({ map: glowMap, color: warm, depthTest: false })));
      glow.position.copy(dir).multiplyScalar(1.004);
      this.group.add(spike, glow);
      this.markers.push({ code: p.code, lat: p.lat, lon: p.lon, dir, spike, glow, base: 0.05 + 0.16 * p.size });
      if (dir.distanceTo(origin) < 0.02) continue;
      const mid = origin.clone().add(dir).normalize().multiplyScalar(1 + 0.18 * origin.distanceTo(dir));
      const curve = new THREE.QuadraticBezierCurve3(origin.clone().multiplyScalar(1.002), mid, dir.clone().multiplyScalar(1.002));
      const strength = 0.18 + 0.4 * p.size;
      const arc = new THREE.Line(new THREE.BufferGeometry().setFromPoints(curve.getPoints(64)), new THREE.LineBasicMaterial(additive({ color: warm })));
      const dot = new THREE.Sprite(new THREE.SpriteMaterial(additive({ map: glowMap, color: warm })));
      dot.scale.setScalar(0.035 + 0.03 * p.size);
      dot.visible = !still;
      this.group.add(arc, dot);
      this.pulses.push({ curve, arc, dot, strength, t: Math.random(), speed: 0.12 + 0.18 * p.size });
    }
  }

  show(altitude, t, dt, matrix, lit) {
    const seen = smoothstep(altitude, 0.25, 1.6);
    this.group.visible = seen > 0.003;
    for (const m of this.markers) {
      const on = m.code === lit;
      const front = m.dir.clone().transformDirection(matrix).z;
      m.glow.material.opacity = seen * smoothstep(front, 0.05, 0.3);
      m.glow.scale.setScalar(m.base * (on ? 1.8 : 1 + 0.06 * Math.sin(t * 2 + m.dir.x * 9)));
      m.spike.material.opacity = seen * (on ? 1 : 0.85);
    }
    for (const p of this.pulses) {
      p.t = (p.t + dt * p.speed) % 1;
      p.dot.position.copy(p.curve.getPoint(p.t));
      p.dot.material.opacity = seen * Math.sin(p.t * Math.PI);
      p.arc.material.opacity = seen * p.strength;
    }
  }

  dispose() {
    this.group.traverse((n) => { n.geometry?.dispose(); n.material?.dispose(); });
    this.group.removeFromParent();
  }
}

export class Globe {
  constructor(host, still) {
    this.host = host;
    this.still = still;
    this.progress = still ? 1 : 0;
    this.lit = null;
    this.target = null;
    this.velocity = 0;
    this.touched = -Infinity;
    this.cold = true;
    this.room = 0.74;
    this.dock = facing(RESTING);
    this.renderer = new THREE.WebGLRenderer({ antialias: true });
    this.renderer.setClearColor(0x010208, 1);
    host.appendChild(this.renderer.domElement);
    this.camera = new THREE.PerspectiveCamera(30, 1, 0.001, 200);
    this.build();
    this.steer();
    this.timer = new THREE.Timer();
    requestAnimationFrame(() => this.frame());
  }

  build() {
    this.scene = new THREE.Scene();
    this.scene.add(starfield(2600, 60, 1.2, 0.8), starfield(260, 60, 2.2, 1));
    const sun = new THREE.Sprite(new THREE.SpriteMaterial(additive({ map: glowTexture("rgba(255,255,255,1)", "rgba(140,190,255,0.35)") })));
    sun.position.set(0.82, 0.74, -0.1);
    sun.scale.setScalar(0.8);
    this.tilt = new THREE.Group();
    this.spin = new THREE.Group();
    this.tilt.add(this.spin);
    this.scene.add(sun, this.tilt);
    const sunDir = new THREE.Vector3(0.75, 0.6, -0.3).normalize();
    const load = (name) => {
      const map = new THREE.Texture();
      map.colorSpace = THREE.NoColorSpace;
      map.anisotropy = this.renderer.capabilities.getMaxAnisotropy();
      map.flipY = false;
      new THREE.ImageBitmapLoader().setOptions({ imageOrientation: "flipY", premultiplyAlpha: "none", colorSpaceConversion: "none" }).load(name, (image) => {
        map.image = image;
        map.needsUpdate = true;
        this.cold = true;
      });
      return map;
    };
    this.reveal = { value: 0 };
    this.spin.add(new THREE.Mesh(new THREE.SphereGeometry(1, 256, 256), new THREE.ShaderMaterial({
      uniforms: { map: { value: load("earth-night.jpg") }, heights: { value: load("earth-topology.png") }, texel: { value: new THREE.Vector2(1 / 2048, 1 / 1024) }, sunDir: { value: sunDir }, reveal: this.reveal },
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
        uniform float reveal;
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
          gl_FragColor = vec4(mix(vec3(0.006, 0.011, 0.024), color, reveal), 1.0);
        }`,
    })));
    this.scene.add(new THREE.Mesh(new THREE.SphereGeometry(1.055, 96, 96), new THREE.ShaderMaterial(additive({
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
    }))));
    this.beacon = new THREE.Sprite(new THREE.SpriteMaterial(additive({ map: glowTexture("rgba(255,255,255,1)", "rgba(120,190,255,0.5)"), depthTest: false })));
    this.beacon.position.copy(latLon(SINGAPORE.lat, SINGAPORE.lon, 1.0004));
    this.spin.add(this.beacon);
  }

  async loadMaps() {
    const [roads, borders] = await Promise.all(["singapore.json", "borders.json"].map((u) => fetch(u).then((r) => r.json())));
    this.city = new City(roads);
    this.spin.add(this.city.group);
    await this.city.build();
    const at = [];
    for (const rings of Object.values(borders)) for (const ring of rings) for (let i = 0; i + 3 < ring.length; i += 2) {
      const a = latLon(ring[i + 1], ring[i], 1.0015), b = latLon(ring[i + 3], ring[i + 2], 1.0015);
      at.push(a.x, a.y, a.z, b.x, b.y, b.z);
    }
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.Float32BufferAttribute(at, 3));
    this.borders = new THREE.LineSegments(geometry, new THREE.LineBasicMaterial(additive({ color: 0x7d9cd0 })));
    this.spin.add(this.borders);
    this.cold = true;
  }

  setTraffic(data) {
    this.traffic?.dispose();
    this.traffic = null;
    if (!data) return;
    this.traffic = new Traffic(data, this.still);
    this.spin.add(this.traffic.group);
    this.cold = true;
  }

  fly(code) {
    const m = this.traffic?.markers.find((x) => x.code === code);
    if (!m) return;
    this.target = facing(m);
    this.touched = performance.now();
  }

  steer() {
    const canvas = this.renderer.domElement;
    let last = null;
    canvas.addEventListener("pointerdown", (e) => {
      if (this.progress < 0.95) return;
      canvas.setPointerCapture(e.pointerId);
      last = [e.clientX, e.clientY];
      this.target = null;
      this.velocity = 0;
    });
    canvas.addEventListener("pointermove", (e) => {
      if (!last) return;
      const scale = 2 / (this.room * canvas.clientHeight);
      this.velocity = (e.clientX - last[0]) * scale;
      this.dock.yaw += this.velocity;
      this.dock.pitch = clamp(this.dock.pitch + (e.clientY - last[1]) * scale, -1.2, 1.2);
      last = [e.clientX, e.clientY];
      this.touched = performance.now();
    });
    for (const end of ["pointerup", "pointercancel"]) canvas.addEventListener(end, () => { last = null; });
    this.held = () => last !== null;
  }

  fit() {
    const canvas = this.renderer.domElement;
    const w = canvas.clientWidth, h = canvas.clientHeight, ratio = Math.min(devicePixelRatio, 2, Math.sqrt(PIXEL_BUDGET / (w * h)));
    if (!w || !h || (canvas.width === Math.floor(w * ratio) && canvas.height === Math.floor(h * ratio))) return;
    this.renderer.setPixelRatio(ratio);
    this.renderer.setSize(w, h, false);
    this.camera.aspect = w / h;
  }

  move(dt) {
    if (this.target) {
      const k = 1 - Math.pow(0.0015, dt);
      const dy = turn(this.dock.yaw, this.target.yaw);
      this.dock.yaw += dy * k;
      this.dock.pitch += (this.target.pitch - this.dock.pitch) * k;
      if (Math.abs(dy) < 0.002) this.target = null;
    } else if (!this.held()) {
      this.dock.yaw += this.velocity;
      this.velocity *= Math.pow(0.02, dt);
      if (!this.still && this.progress > 0.98 && performance.now() - this.touched > 5000) this.dock.yaw += dt * 0.03;
    }
  }

  warm() {
    const kept = [];
    this.scene.traverse((n) => {
      kept.push([n, n.visible, n.frustumCulled]);
      n.visible = true;
      n.frustumCulled = false;
    });
    this.renderer.render(this.scene, this.camera);
    for (const [n, visible, culled] of kept) {
      n.visible = visible;
      n.frustumCulled = culled;
    }
    this.cold = false;
  }

  frame() {
    requestAnimationFrame(() => this.frame());
    this.timer.update();
    if (document.hidden) return;
    const dt = Math.min(this.timer.getDelta(), 0.05), t = this.timer.getElapsed();
    this.fit();
    this.move(dt);
    const p = this.progress;
    const close = Math.max(0.0062, 0.0088 / this.camera.aspect) / (2 * HALF_FOV);
    const far = 1 / Math.sin(Math.atan(this.room * HALF_FOV)) - 1;
    const altitude = close * Math.pow(far / close, p);
    const swing = smoothstep(p, 0.3, 1);
    const home = facing(SINGAPORE);
    this.spin.rotation.y = home.yaw + turn(home.yaw, this.dock.yaw) * swing;
    this.tilt.rotation.x = lerp(home.pitch, this.dock.pitch, swing);
    this.camera.position.z = 1 + altitude;
    this.camera.near = Math.min(0.1, altitude * NEAR_FACTOR);
    this.camera.updateProjectionMatrix();
    this.spin.updateWorldMatrix(true, false);
    this.reveal.value = smoothstep(altitude, 0.04, 0.4);
    if (this.borders) this.borders.material.opacity = 0.32 * smoothstep(altitude, 0.03, 0.4);
    this.city?.show(altitude);
    this.traffic?.show(altitude, t, dt, this.spin.matrixWorld, this.lit);
    this.beacon.scale.setScalar(altitude * (this.still ? 0.05 : 0.05 + 0.012 * Math.sin(t * 2.5)));
    this.beacon.material.opacity = 1 - smoothstep(altitude, 0.3, 1.4);
    if (this.cold) this.warm();
    this.renderer.render(this.scene, this.camera);
  }
}
