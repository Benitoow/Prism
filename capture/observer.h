#pragma once
#include "core/runtime.h"
#ifdef SYNTHETIC_TEST
#include "tests/fixture.h"
#else
#include "gta5_signatures.h"
#endif
#include "jitter/temporal.h"
#include <array>
#include "compose/pipeline.h"
#include <wrl/client.h>
namespace capture {
using Microsoft::WRL::ComPtr;
struct Frame {
  unsigned w{}, h{}, number{};
  bool candidate = false, source = false, matched = false;
  ComPtr<ID3D11Resource> scene, z, camera;
  compose::Pipeline pipeline;
  DirectX::XMFLOAT4X4 current{};
  DirectX::XMFLOAT2 jitter{};
  bool captured = false, applied = false, armed = false, success = false,
       failed = false;
  bool replace(ID3D11DeviceContext *, UINT);
  void reset() {
    armed = success;
    if (!success)
      pipeline.invalidate();
    captured = applied = success = false;
    scene.Reset();
    z.Reset();
    camera.Reset();
    candidate = source = matched = false;
  }
  bool canCapture() const {
    return gta::validated && !failed && controls.enabled && w && h &&
           gta::renderW && gta::renderH &&
           fabsf(float(w) / gta::renderW -
                 up::ratio(up::Preset(controls.preset.load()))) <= .02f &&
           fabsf(float(h) / gta::renderH - float(w) / gta::renderW) <= .02f;
  }
  bool target(ID3D11Resource *r) const {
    return canCapture() && camera && camera.Get() == r;
  }
  bool patch(void *p) {
    using namespace DirectX;
    captured = applied = false;
    if (!p || gta::bytes < 64 || gta::offset > gta::bytes - 64 ||
        gta::viewOffset > gta::bytes - 64 || gta::offset == gta::viewOffset)
      return false;
    XMFLOAT4X4 view, projection;
    memcpy(&view, static_cast<char *>(p) + gta::viewOffset, 64);
    memcpy(&projection, static_cast<char *>(p) + gta::offset, 64);
    auto vp = XMLoadFloat4x4(&view) * XMLoadFloat4x4(&projection);
    if (XMMatrixIsNaN(vp) || XMMatrixIsInfinite(vp) ||
        fabsf(XMVectorGetX(XMMatrixDeterminant(vp))) < 1e-10f)
      return false;
    XMStoreFloat4x4(&current, vp);
    captured = true;
    if (!armed || !controls.jitter || !pipeline.ready())
      return false;
    jitter = temporal::sample(number, float(w) / gta::renderW);
    applied = temporal::inject(p, gta::bytes, gta::offset, jitter, gta::renderW,
                               gta::renderH);
    return applied;
  }
  void bind(UINT first, UINT count, ID3D11Buffer *const *list) {
    if (gta::vsSlot < first || gta::vsSlot - first >= count)
      return;
    camera.Reset();
    auto b = list ? list[gta::vsSlot - first] : nullptr;
    if (b) {
      D3D11_BUFFER_DESC desc;
      b->GetDesc(&desc);
      if (desc.ByteWidth == gta::bytes && desc.ByteWidth <= 65536 &&
          (desc.BindFlags & D3D11_BIND_CONSTANT_BUFFER))
        camera = b;
    }
  }
  static bool size(ID3D11Resource *r, UINT width, UINT height) {
    ComPtr<ID3D11Texture2D> t;
    if (!r || FAILED(r->QueryInterface(IID_PPV_ARGS(&t))))
      return false;
    D3D11_TEXTURE2D_DESC desc;
    t->GetDesc(&desc);
    return desc.Width == width && desc.Height == height &&
           desc.SampleDesc.Count == 1;
  }
  void targets(UINT n, ID3D11RenderTargetView *const *list,
               ID3D11DepthStencilView *d) {
    candidate = false;
    if (!n || !list || !list[0] || !gta::renderW)
      return;
    ComPtr<ID3D11Resource> r;
    list[0]->GetResource(&r);
    if (!d) {
      candidate = scene && z && size(r.Get(), w, h);
      return;
    }
    D3D11_RENDER_TARGET_VIEW_DESC c;
    list[0]->GetDesc(&c);
    D3D11_DEPTH_STENCIL_VIEW_DESC ds;
    d->GetDesc(&ds);
    if (c.Format != gta::color || ds.Format != gta::depth ||
        !size(r.Get(), gta::renderW, gta::renderH))
      return;
    ComPtr<ID3D11Resource> dr;
    d->GetResource(&dr);
    if (size(dr.Get(), gta::renderW, gta::renderH)) {
      scene = r;
      z = dr;
      source = false;
    }
  }
  void inputs(UINT first, UINT n, ID3D11ShaderResourceView *const *list) {
    if (gta::srvSlot < first || gta::srvSlot - first >= n)
      return;
    auto v = list ? list[gta::srvSlot - first] : nullptr;
    ComPtr<ID3D11Resource> r;
    if (v)
      v->GetResource(&r);
    source = scene && scene.Get() == r.Get();
  }
};
} // namespace capture
