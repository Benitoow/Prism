#include "pipeline.h"
using namespace DirectX;
namespace compose {
bool Pipeline::prepare(ID3D11Device *d, up::Size s, const wchar_t *dir) {
  *this = Pipeline{};
  if (!d || !s.valid())
    return false;
  auto make = [&](Texture &t, DXGI_FORMAT fmt, bool native) {
    D3D11_TEXTURE2D_DESC desc{native ? s.outW : s.w,
                              native ? s.outH : s.h,
                              1,
                              1,
                              fmt,
                              {1, 0},
                              D3D11_USAGE_DEFAULT,
                              D3D11_BIND_SHADER_RESOURCE |
                                  D3D11_BIND_UNORDERED_ACCESS};
    return SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &t));
  };
  if (!make(depth, DXGI_FORMAT_R32_FLOAT, false) ||
      !make(motion, DXGI_FORMAT_R16G16_FLOAT, false) ||
      !make(output, DXGI_FORMAT_R16G16B16A16_FLOAT, true))
    return false;
  size = s;
  try {
    if (dir) {
      auto sdk = up::makeSdk(dir);
      if (sdk->init(d, s)) {
        backend = std::move(sdk);
        return true;
      }
    }
    auto native = up::makeFsr2();
    if (!native->init(d, s))
      return false;
    backend = std::move(native);
    return true;
  } catch (...) {
    return false;
  }
}
bool Pipeline::draw(ID3D11DeviceContext *c, ID3D11Resource *scene,
                    ID3D11Resource *z, ID3D11Resource *dest,
                    const XMFLOAT4X4 &vp, XMFLOAT2 jitter, bool applied,
                    View view, float sharp, float nearZ, float farZ,
                    float fov) {
  if (!backend || !c || !scene || !z || !dest || dest == scene || dest == z)
    return false;
  Texture color, source, target;
  if (FAILED(scene->QueryInterface(IID_PPV_ARGS(&color))) ||
      FAILED(z->QueryInterface(IID_PPV_ARGS(&source))) ||
      FAILED(dest->QueryInterface(IID_PPV_ARGS(&target))))
    return false;
  D3D11_TEXTURE2D_DESC a, b;
  source->GetDesc(&a);
  target->GetDesc(&b);
  if ((a.Format != DXGI_FORMAT_R32_TYPELESS &&
       a.Format != DXGI_FORMAT_R32_FLOAT &&
       a.Format != DXGI_FORMAT_D32_FLOAT) ||
      b.Format != DXGI_FORMAT_R16G16B16A16_FLOAT || a.Width != size.w ||
      a.Height != size.h || b.Width != size.outW || b.Height != size.outH ||
      a.SampleDesc.Count != 1 || b.SampleDesc.Count != 1 || a.MipLevels != 1 ||
      b.MipLevels != 1 || a.ArraySize != 1 || b.ArraySize != 1 ||
      b.Usage != D3D11_USAGE_DEFAULT)
    return false;
  auto now = Clock::now();
  float ms = std::chrono::duration<float, std::milli>(now - last).count();
  bool reset = !history || ms > 100 || ms <= 0;
  history = false;
  Camera cam{{}, reset ? vp : previous, size.w, size.h, jitter.x, jitter.y};
  auto inv = XMMatrixInverse(nullptr, XMLoadFloat4x4(&vp));
  if (XMMatrixIsNaN(inv) || XMMatrixIsInfinite(inv))
    return false;
  XMStoreFloat4x4(&cam.inverseCurrent, inv);
  c->CopyResource(depth.Get(), source.Get());
  up::Frame f{
      c,    color.Get(),         depth.Get(), motion.Get(), output.Get(), 0,
      0,    reset ? 16.67f : ms, nearZ,       farZ,         fov,          sharp,
      reset};
  if (!run(*backend, size, f, cam, view, applied))
    return false;
  c->CopyResource(dest, output.Get());
  last = now;
  previous = vp;
  history = view == View::Upscaled;
  return true;
}
} // namespace compose
