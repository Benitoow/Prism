#include "capture/observer.h"
#include <memory>
using namespace capture;
using State = std::shared_ptr<Frame>;
template <class T, class Derived> struct Wrapper : T {
  T *base;
  State state;
  std::atomic<ULONG> refs{1};
  Wrapper(T *p, State s) : base(p), state(s) {}
  HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id, void **out) override {
    if (!out)
      return E_POINTER;
    if (id == __uuidof(T) || id == __uuidof(IUnknown)) {
      *out = static_cast<T *>(this);
      AddRef();
      return S_OK;
    }
    return base->QueryInterface(id, out);
  }
  ULONG STDMETHODCALLTYPE AddRef() override { return ++refs; }
  ULONG STDMETHODCALLTYPE Release() override {
    auto n = --refs;
    if (!n) {
      base->Release();
      delete static_cast<Derived *>(this);
    }
    return n;
  }
};
template <class W, class T> void wrap(T **p, State state) {
  if (p && *p)
    if (auto w = new (std::nothrow) W(*p, state))
      *p = w;
}
struct Context final : Wrapper<ID3D11DeviceContext, Context> {
  using Wrapper::Wrapper;
#include "ID3D11DeviceContext.inc"
  ID3D11Resource *mapped = nullptr;
  void *destination = nullptr;
  alignas(16) std::array<unsigned char, 65536> shadow{};
  HRESULT onMap(ID3D11Resource *r, UINT sub, D3D11_MAP type, UINT flags,
                D3D11_MAPPED_SUBRESOURCE *out) {
    auto hr = base->Map(r, sub, type, flags, out);
    if (SUCCEEDED(hr) && out && !mapped && !sub &&
        type == D3D11_MAP_WRITE_DISCARD && state->target(r)) {
      mapped = r;
      destination = out->pData;
      out->pData = shadow.data();
    }
    return hr;
  }
  void onUnmap(ID3D11Resource *r, UINT sub) {
    if (mapped && r == mapped && !sub) {
      if (state->target(r))
        state->patch(shadow.data());
      memcpy(destination, shadow.data(), gta::bytes);
      mapped = nullptr;
    }
    base->Unmap(r, sub);
  }
  void onUpdateSubresource(ID3D11Resource *r, UINT sub, const D3D11_BOX *box,
                           const void *p, UINT pitch, UINT slice) {
    if (!mapped && !sub && !box && p && state->target(r)) {
      memcpy(shadow.data(), p, gta::bytes);
      if (state->patch(shadow.data()))
        p = shadow.data();
    }
    base->UpdateSubresource(r, sub, box, p, pitch, slice);
  }
  void onVSSetConstantBuffers(UINT a, UINT n, ID3D11Buffer *const *l) {
    state->bind(a, n, l);
    base->VSSetConstantBuffers(a, n, l);
  }
  void onOMSetRenderTargets(UINT n, ID3D11RenderTargetView *const *l,
                            ID3D11DepthStencilView *d) {
    state->targets(n, l, d);
    base->OMSetRenderTargets(n, l, d);
  }
  void onPSSetShaderResources(UINT a, UINT n,
                              ID3D11ShaderResourceView *const *l) {
    state->inputs(a, n, l);
    base->PSSetShaderResources(a, n, l);
  }
  void onDraw(UINT n, UINT first) {
    if (state->candidate && state->source && n == gta::vertices)
      if (state->replace(base, first))
        return;
    base->Draw(n, first);
  }
};
struct Device final : Wrapper<ID3D11Device, Device> {
  using Wrapper::Wrapper;
#include "ID3D11Device.inc"
  void onGetImmediateContext(ID3D11DeviceContext **p) {
    base->GetImmediateContext(p);
    wrap<Context>(p, state);
  }
};
struct Chain final : Wrapper<IDXGISwapChain, Chain> {
  using Wrapper::Wrapper;
#include "IDXGISwapChain.inc"
  bool warned = false;
  HRESULT onPresent(UINT sync, UINT flags) {
    if (!(flags & DXGI_PRESENT_TEST)) {
      controls.poll();
      if (!state->matched && !warned) {
        logLine("Pass missing, keeping original draw");
        warned = true;
      }
      state->reset();
      ++state->number;
    }
    return base->Present(sync, flags);
  }
  HRESULT onResizeBuffers(UINT n, UINT w, UINT h, DXGI_FORMAT f, UINT flags) {
    state->reset();
    state->pipeline = {};
    state->armed = false;
    state->failed = false;
    auto hr = base->ResizeBuffers(n, w, h, f, flags);
    readSize();
    return hr;
  }
  void readSize() {
    DXGI_SWAP_CHAIN_DESC d{};
    if (SUCCEEDED(base->GetDesc(&d))) {
      state->w = d.BufferDesc.Width;
      state->h = d.BufferDesc.Height;
    }
  }
};
void observe(ID3D11Device **d, ID3D11DeviceContext **c, IDXGISwapChain **s) {
  try {
    auto frame = std::make_shared<Frame>();
    if (s && *s) {
      auto chain = new (std::nothrow) Chain(*s, frame);
      if (!chain)
        return;
      chain->readSize();
      *s = chain;
    }
    wrap<Context>(c, frame);
    wrap<Device>(d, frame);
  } catch (...) {
    logLine("Observation unavailable");
  }
}

bool capture::Frame::replace(ID3D11DeviceContext *c, UINT first) {
  if (matched || first || !canCapture() || !captured || !gta::vertices ||
      gta::srvSlot >= D3D11_COMMONSHADER_INPUT_RESOURCE_SLOT_COUNT)
    return false;
  ComPtr<ID3D11RenderTargetView> rt;
  ComPtr<ID3D11DepthStencilView> ds;
  c->OMGetRenderTargets(1, &rt, &ds);
  if (!rt || ds)
    return false;
  ComPtr<ID3D11ShaderResourceView> srv;
  c->PSGetShaderResources(gta::srvSlot, 1, &srv);
  if (!srv)
    return false;
  ComPtr<ID3D11Resource> src, dst;
  srv->GetResource(&src);
  rt->GetResource(&dst);
  if (src.Get() != scene.Get() || !size(dst.Get(), w, h))
    return false;
  matched = true;
  if (!pipeline.ready()) {
    ComPtr<ID3D11Device> d;
    c->GetDevice(&d);
    if (!pipeline.prepare(d.Get(), {gta::renderW, gta::renderH, w, h},
                          controls.sdk ? controls.amd : nullptr)) {
      failed = true;
      logLine("Initialization failed, keeping original draw");
      return false;
    }
    logLine(pipeline.provider());
  }
  success = pipeline.draw(c, src.Get(), z.Get(), dst.Get(), current, jitter,
                          applied, compose::View(controls.view.load()),
                          controls.sharpness, gta::nearZ, gta::farZ, gta::fov);
  if (!success) {
    failed = true;
    logLine("Incompatible pass, keeping original draw");
  }
  return success;
}
