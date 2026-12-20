#include "compose/pass.h"
#include "check.h"
#include "upscale/IUpscaler.h"
#include <cstring>
#include <wrl/client.h>
using Microsoft::WRL::ComPtr;
int wmain(int argc, wchar_t **argv) {
  bool sdk = argc >= 2;
  up::Size size{128, 72, 256, 144};
  if (argc == 3)
    size = wcscmp(argv[2], L"1200") == 0 ? up::Size{1280, 800, 1920, 1200}
                                         : up::Size{1920, 1200, 2880, 1800};
  printf("%ux%u -> %ux%u\n", size.w, size.h, size.outW, size.outH);
  ComPtr<ID3D11Device> d;
  ComPtr<ID3D11DeviceContext> c;
  CHECK(SUCCEEDED(D3D11CreateDevice(
      nullptr, sdk ? D3D_DRIVER_TYPE_HARDWARE : D3D_DRIVER_TYPE_WARP, nullptr,
      0, nullptr, 0, D3D11_SDK_VERSION, &d, nullptr, &c)));
  auto backend = up::makeFsr2();
#ifdef SDK_TEST
  if (sdk)
    backend = up::makeSdk(argv[1]);
#endif
  CHECK(!backend->init(d.Get(), {}));
  CHECK(backend->init(d.Get(), size));
  printf("%s\n", backend->provider());
  fflush(stdout);
  auto tex = [&](DXGI_FORMAT format, bool out = false) {
    D3D11_TEXTURE2D_DESC desc{out ? size.outW : size.w,
                              out ? size.outH : size.h,
                              1,
                              1,
                              format,
                              {1, 0},
                              D3D11_USAGE_DEFAULT,
                              D3D11_BIND_SHADER_RESOURCE |
                                  D3D11_BIND_UNORDERED_ACCESS};
    ComPtr<ID3D11Texture2D> t;
    d->CreateTexture2D(&desc, nullptr, &t);
    return t;
  };
  auto color = tex(DXGI_FORMAT_R16G16B16A16_FLOAT),
       depth = tex(DXGI_FORMAT_R32_FLOAT),
       motion = tex(DXGI_FORMAT_R16G16_FLOAT),
       out = tex(DXGI_FORMAT_R16G16B16A16_FLOAT, true);
  CHECK(color && depth && motion && out);
  for (auto t : {color.Get(), depth.Get(), motion.Get(), out.Get()}) {
    ComPtr<ID3D11UnorderedAccessView> v;
    CHECK(SUCCEEDED(d->CreateUnorderedAccessView(t, nullptr, &v)));
    float value = t == color.Get() || t == depth.Get() ? .5f : 0;
    float rgba[] = {value, value, value, value};
    c->ClearUnorderedAccessViewFloat(v.Get(), rgba);
  }
  up::Frame f{c.Get(), color.Get(), depth.Get(), motion.Get(), nullptr};
  CHECK(!backend->dispatch(f));
  f.output = out.Get();

  D3D11_TEXTURE2D_DESC desc;
  out->GetDesc(&desc);
  desc.BindFlags = 0;
  desc.Usage = D3D11_USAGE_STAGING;
  desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
  ComPtr<ID3D11Texture2D> stage;
  CHECK(SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &stage)));
  using namespace DirectX;
  compose::Camera camera{};
  camera.w = size.w;
  camera.h = size.h;
  XMStoreFloat4x4(&camera.inverseCurrent, XMMatrixIdentity());
  c->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_LINELIST);
  for (unsigned mode : {1, 2, 3, 4, 0, 0}) {
    XMStoreFloat4x4(&camera.previous,
                    mode == 3 ? XMMatrixTranslation(16.f / size.w, 0, 0)
                              : XMMatrixIdentity());
    CHECK(compose::run(*backend, size, f, camera, compose::View(mode), false));
    D3D11_PRIMITIVE_TOPOLOGY topology;
    c->IAGetPrimitiveTopology(&topology);
    CHECK(topology == D3D11_PRIMITIVE_TOPOLOGY_LINELIST);
    c->CopyResource(stage.Get(), out.Get());
    D3D11_MAPPED_SUBRESOURCE map{};
    CHECK(SUCCEEDED(c->Map(stage.Get(), 0, D3D11_MAP_READ, 0, &map)));
    auto red = *reinterpret_cast<unsigned short *>(
        static_cast<char *>(map.pData) + 12 * map.RowPitch + size.outW / 2 * 8);
    c->Unmap(stage.Get(), 0);
    printf("Sample red FP16: %04x\n", red);
    if (mode == 3) {
      CHECK(red >= 0x39ff && red <= 0x3a01);
    } else if (mode == 4) {
      CHECK(red == 0x3c00);
    } else {
      CHECK(red >= 0x3400 && red <= 0x3a00);
    }
  }
  CHECK(backend->resize({128, 72, 192, 108}));
}
