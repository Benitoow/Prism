#pragma once
#include <DirectXMath.h>
#include <algorithm>
#include <cmath>
#include <cstring>
namespace temporal {
using namespace DirectX;
inline float halton(unsigned i, unsigned base) {
  float v = 0, f = 1;
  for (; i; i /= base) {
    f /= base;
    v += (i % base) * f;
  }
  return v;
}
inline unsigned phases(float ratio) {
  return (std::max)(16u, unsigned(8 * ratio * ratio));
}
inline XMFLOAT2 sample(unsigned frame, float ratio) {
  unsigned i = frame % phases(ratio) + 1;
  return {halton(i, 2) - .5f, halton(i, 3) - .5f};
}
// Row vectors. Translate clip.xy by clip.w times the desired offset in NDC.
inline bool inject(void *bytes, size_t length, size_t offset, XMFLOAT2 j,
                   unsigned w, unsigned h) {
  if (!bytes || !w || !h || offset > length || length - offset < 64 ||
      offset % 16)
    return false;
  XMFLOAT4X4 m;
  memcpy(&m, static_cast<char *>(bytes) + offset, 64);
  if (fabsf(m._34) < .5f || fabsf(m._44) > .0001f)
    return false;
  for (int r = 0; r < 4; ++r) {
    m.m[r][0] += 2 * j.x / w * m.m[r][3];
    m.m[r][1] -= 2 * j.y / h * m.m[r][3];
    for (float x : m.m[r])
      if (!std::isfinite(x))
        return false;
  }
  memcpy(static_cast<char *>(bytes) + offset, &m, 64);
  return true;
}
inline XMFLOAT2 motion(XMFLOAT2 uv, float z, const XMMATRIX &inv,
                       const XMMATRIX &prev, float w, float h) {
  auto p =
      XMVector4Transform(XMVectorSet(2 * uv.x - 1, 1 - 2 * uv.y, z, 1), inv);
  auto q = XMVector4Transform(p, prev);
  float d = XMVectorGetW(q);
  if (d <= 1e-6f)
    return {};
  return {(.5f + .5f * XMVectorGetX(q) / d - uv.x) * w,
          (.5f - .5f * XMVectorGetY(q) / d - uv.y) * h};
}
} // namespace temporal
