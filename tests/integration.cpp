#include "core/runtime.h"
#include "check.h"
#include "fixture.h"
#ifdef CAPTURE_FIXTURE
#include <renderdoc_app.h>
#endif
#include <DirectXMath.h>
#include <wrl/client.h>
using Microsoft::WRL::ComPtr;
using namespace DirectX;
Controls controls;
void Controls::poll() {}
void logLine(const char *s) { puts(s); }
int main() {
  controls.jitter = true;
  controls.enabled = true;
  controls.preset = 2;
  HWND window =
      CreateWindowW(L"STATIC", L"DX11 test", WS_POPUP, 0, 0, 256, 144, nullptr,
                    nullptr, GetModuleHandleW(nullptr), nullptr);
  CHECK(window);
  DXGI_SWAP_CHAIN_DESC swap{};
  swap.BufferDesc = {256, 144, {0, 1}, DXGI_FORMAT_R8G8B8A8_UNORM};
  swap.BufferCount = 1;
  swap.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
  swap.OutputWindow = window;
  swap.Windowed = TRUE;
  swap.SampleDesc.Count = 1;
  ComPtr<ID3D11Device> d;
  ComPtr<ID3D11DeviceContext> c;
  ComPtr<IDXGISwapChain> s;
  CHECK(SUCCEEDED(D3D11CreateDeviceAndSwapChain(
      nullptr, D3D_DRIVER_TYPE_WARP, nullptr, 0, nullptr, 0, D3D11_SDK_VERSION,
      &swap, &s, &d, nullptr, &c)));
  observe(d.GetAddressOf(), c.GetAddressOf(), s.GetAddressOf());
  D3D11_TEXTURE2D_DESC desc{128,
                            72,
                            1,
                            1,
                            gta::color,
                            {1, 0},
                            D3D11_USAGE_DEFAULT,
                            D3D11_BIND_RENDER_TARGET |
                                D3D11_BIND_SHADER_RESOURCE};
  ComPtr<ID3D11Texture2D> color, z, dest, stage;
  CHECK(SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &color)));
  desc.Format = gta::depth;
  desc.BindFlags = D3D11_BIND_DEPTH_STENCIL;
  CHECK(SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &z)));
  desc.Format = gta::color;
  desc.BindFlags = D3D11_BIND_RENDER_TARGET;
  desc.Width = 256;
  desc.Height = 144;
  CHECK(SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &dest)));
  desc.Usage = D3D11_USAGE_STAGING;
  desc.BindFlags = 0;
  desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
  CHECK(SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &stage)));
  ComPtr<ID3D11RenderTargetView> rt, native;
  ComPtr<ID3D11DepthStencilView> ds;
  ComPtr<ID3D11ShaderResourceView> srv;
  CHECK(SUCCEEDED(d->CreateRenderTargetView(color.Get(), nullptr, &rt)));
  CHECK(SUCCEEDED(d->CreateRenderTargetView(dest.Get(), nullptr, &native)));
  CHECK(SUCCEEDED(d->CreateDepthStencilView(z.Get(), nullptr, &ds)));
  CHECK(SUCCEEDED(d->CreateShaderResourceView(color.Get(), nullptr, &srv)));
  ComPtr<ID3D11Buffer> buffer, update, read;
  D3D11_BUFFER_DESC cb{128, D3D11_USAGE_DYNAMIC, D3D11_BIND_CONSTANT_BUFFER,
                       D3D11_CPU_ACCESS_WRITE};
  CHECK(SUCCEEDED(d->CreateBuffer(&cb, nullptr, &buffer)));
  cb.Usage = D3D11_USAGE_DEFAULT;
  cb.CPUAccessFlags = 0;
  CHECK(SUCCEEDED(d->CreateBuffer(&cb, nullptr, &update)));
  cb.Usage = D3D11_USAGE_STAGING;
  cb.BindFlags = 0;
  cb.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
  CHECK(SUCCEEDED(d->CreateBuffer(&cb, nullptr, &read)));
  XMFLOAT4X4 matrices[2];
  XMStoreFloat4x4(matrices, XMMatrixIdentity());
  XMStoreFloat4x4(matrices + 1,
                  XMMatrixPerspectiveFovLH(1, 16.f / 9, .1f, 1000));
  float gray[] = {.5f, .5f, .5f, 1}, black[4]{};
#ifdef CAPTURE_FIXTURE
  if (auto module = GetModuleHandleW(L"renderdoc.dll")) {
    auto getApi = reinterpret_cast<pRENDERDOC_GetAPI>(
        GetProcAddress(module, "RENDERDOC_GetAPI"));
    RENDERDOC_API_1_0_0 *api = nullptr;
    CHECK(getApi && getApi(eRENDERDOC_API_Version_1_0_0,
                           reinterpret_cast<void **>(&api)));
    api->TriggerCapture();
  }
#endif
  for (int frame = 0; frame < 4; ++frame) {
    c->ClearState();
    auto *b = frame == 2 ? update.Get() : buffer.Get();
    c->VSSetConstantBuffers(1, 1, &b);
    D3D11_MAPPED_SUBRESOURCE m{};
    if (frame == 2)
      c->UpdateSubresource(b, 0, nullptr, matrices, 0, 0);
    else {
      CHECK(SUCCEEDED(c->Map(b, 0, D3D11_MAP_WRITE_DISCARD, 0, &m)));
      memcpy(m.pData, matrices, 128);
      c->Unmap(b, 0);
    }
    c->CopyResource(read.Get(), b);
    CHECK(SUCCEEDED(c->Map(read.Get(), 0, D3D11_MAP_READ, 0, &m)));
    bool changed = memcmp(matrices, m.pData, 128) != 0;
    c->Unmap(read.Get(), 0);
    CHECK(changed == (frame == 1 || frame == 2));
    c->ClearRenderTargetView(rt.Get(), gray);
    c->ClearRenderTargetView(native.Get(), black);
    c->ClearDepthStencilView(ds.Get(), D3D11_CLEAR_DEPTH, .5f, 0);
    c->OMSetRenderTargets(1, rt.GetAddressOf(), ds.Get());
    c->OMSetRenderTargets(1, native.GetAddressOf(), nullptr);
    c->PSSetShaderResources(2, 1, srv.GetAddressOf());
    c->Draw(3, 0);
    c->CopyResource(stage.Get(), dest.Get());
    CHECK(SUCCEEDED(c->Map(stage.Get(), 0, D3D11_MAP_READ, 0, &m)));
    auto red = *reinterpret_cast<unsigned short *>(
        static_cast<char *>(m.pData) + 72 * m.RowPitch + 128 * 8);
    c->Unmap(stage.Get(), 0);
    CHECK(frame == 3 ? red == 0 : (red >= 0x3400 && red <= 0x3a00));
    CHECK(SUCCEEDED(s->Present(0, 0)));
    if (frame == 2)
      controls.enabled = false;
  }
  c->ClearState();
  CHECK(SUCCEEDED(s->ResizeBuffers(1, 320, 180, DXGI_FORMAT_UNKNOWN, 0)));
  s.Reset();
  DestroyWindow(window);
}
