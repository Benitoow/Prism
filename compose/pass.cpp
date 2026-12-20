#include "pass.h"
#include <d3d11_1.h>
#include <wrl/client.h>
#include "camera_cs.h"
#include "view_cs.h"
namespace compose {
using Microsoft::WRL::ComPtr;
namespace {
struct Isolation {
  ID3D11DeviceContext1 *c;
  ComPtr<ID3DDeviceContextState> saved;
  Isolation(ID3D11DeviceContext1 *c, ID3DDeviceContextState *clean) : c(c) {
    c->SwapDeviceContextState(clean, &saved);
  }
  ~Isolation() { c->SwapDeviceContextState(saved.Get(), nullptr); }
};
bool compute(ID3D11Device *d, ID3D11DeviceContext *c, const BYTE *code,
             size_t length, const void *data, UINT bytes,
             ID3D11Texture2D **inputs, UINT n, ID3D11Texture2D *dest, UINT w,
             UINT h) {
  ComPtr<ID3D11ComputeShader> cs;
  ComPtr<ID3D11Buffer> cb;
  ComPtr<ID3D11UnorderedAccessView> out;
  D3D11_BUFFER_DESC desc{bytes, D3D11_USAGE_IMMUTABLE,
                         D3D11_BIND_CONSTANT_BUFFER};
  D3D11_SUBRESOURCE_DATA init{data};
  if (FAILED(d->CreateComputeShader(code, length, nullptr, &cs)) ||
      FAILED(d->CreateBuffer(&desc, &init, &cb)) ||
      FAILED(d->CreateUnorderedAccessView(dest, nullptr, &out)))
    return false;
  ComPtr<ID3D11ShaderResourceView> views[3];
  ID3D11ShaderResourceView *raw[3]{};
  for (UINT i = 0; i < n; ++i) {
    if (FAILED(d->CreateShaderResourceView(inputs[i], nullptr, &views[i])))
      return false;
    raw[i] = views[i].Get();
  }
  c->CSSetShader(cs.Get(), nullptr, 0);
  c->CSSetConstantBuffers(0, 1, cb.GetAddressOf());
  c->CSSetShaderResources(0, n, raw);
  c->CSSetUnorderedAccessViews(0, 1, out.GetAddressOf(), nullptr);
  c->Dispatch((w + 7) / 8, (h + 7) / 8, 1);
  c->ClearState();
  return true;
}
} // namespace
bool run(up::IUpscaler &backend, up::Size s, up::Frame f, const Camera &cam,
         View view, bool jitter) {
  if (!f.context || cam.w != s.w || cam.h != s.h || UINT(view) > 4)
    return false;
  ComPtr<ID3D11Device> d;
  f.context->GetDevice(&d);
  ComPtr<ID3D11Device1> d1;
  ComPtr<ID3D11DeviceContext1> c;
  ComPtr<ID3DDeviceContextState> clean;
  auto level = d->GetFeatureLevel();
  if (!f.valid(s, d.Get()) || FAILED(d.As(&d1)) ||
      FAILED(f.context->QueryInterface(IID_PPV_ARGS(&c))) ||
      FAILED(d1->CreateDeviceContextState(0, &level, 1, D3D11_SDK_VERSION,
                                          __uuidof(ID3D11Device), nullptr,
                                          &clean)))
    return false;
  Isolation guard(c.Get(), clean.Get());
  Camera constants = cam;
  f.jitterX = constants.jitterX = jitter ? cam.jitterX : 0;
  f.jitterY = constants.jitterY = jitter ? cam.jitterY : 0;
  static_assert(sizeof(Camera) == 144);
  if (!compute(d.Get(), c.Get(), camera_cs, sizeof(camera_cs), &constants,
               sizeof(constants), &f.depth, 1, f.motion, s.w, s.h))
    return false;
  if (view == View::Upscaled)
    return backend.dispatch(f);
  struct {
    up::Size size;
    UINT mode, enabled;
    float x, y;
  } args{s, UINT(view), UINT(jitter), f.jitterX, f.jitterY};
  ID3D11Texture2D *inputs[] = {f.color, f.depth, f.motion};
  return compute(d.Get(), c.Get(), view_cs, sizeof(view_cs), &args,
                 sizeof(args), inputs, 3, f.output, s.outW, s.outH);
}
} // namespace compose
