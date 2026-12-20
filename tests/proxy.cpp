#include "check.h"
#include <d3d11.h>
#include <fstream>
#include <string>
#include <wrl/client.h>
using Microsoft::WRL::ComPtr;
int wmain(int argc, wchar_t **argv) {
  CHECK(argc == 3 || argc == 4);
  auto mod = LoadLibraryW(argv[1]);
  CHECK(mod);
  std::ifstream input(argv[2]);
  unsigned ordinal, n = 0;
  std::string name;
  while (input >> ordinal >> name) {
    auto p = GetProcAddress(mod, name.c_str());
    CHECK(p && p == GetProcAddress(mod, MAKEINTRESOURCEA(ordinal)));
    ++n;
  }
  CHECK(n == 51);

  auto create = reinterpret_cast<decltype(&D3D11CreateDevice)>(
      GetProcAddress(mod, "D3D11CreateDevice"));
  ComPtr<ID3D11Device> d;
  ComPtr<ID3D11DeviceContext> c;
  CHECK(SUCCEEDED(create(nullptr, D3D_DRIVER_TYPE_WARP, nullptr, 0, nullptr, 0,
                         D3D11_SDK_VERSION, &d, nullptr, &c)));
  ComPtr<IDXGIDevice> dx;
  CHECK(SUCCEEDED(d.As(&dx)));
  ComPtr<IUnknown> obj;
  auto convert =
      reinterpret_cast<HRESULT(WINAPI *)(IDXGIDevice *, IUnknown **)>(
          GetProcAddress(mod, "CreateDirect3D11DeviceFromDXGIDevice"));
  auto hr = convert(dx.Get(), &obj);
  if (argc == 4) {
    CHECK(hr == S_FALSE && !obj);
  } else {
    CHECK(hr == S_OK && obj);
  }
  D3D11_BUFFER_DESC desc{64, D3D11_USAGE_DYNAMIC, D3D11_BIND_CONSTANT_BUFFER,
                         D3D11_CPU_ACCESS_WRITE};
  ComPtr<ID3D11Buffer> b;
  CHECK(SUCCEEDED(d->CreateBuffer(&desc, nullptr, &b)));
  c->VSSetConstantBuffers(0, 1, b.GetAddressOf());
  D3D11_MAPPED_SUBRESOURCE map{};
  CHECK(SUCCEEDED(c->Map(b.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &map)));
  memset(map.pData, 42, 64);
  c->Unmap(b.Get(), 0);
  c->ClearState();
  ComPtr<ID3D11DeviceContext> other;
  d->GetImmediateContext(&other);
  CHECK(other);
}
