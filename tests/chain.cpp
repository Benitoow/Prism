#include <dxgi.h>
// Distinguishable success code to prove this single export used the optional
// chain.
extern "C" __declspec(dllexport) HRESULT WINAPI
CreateDirect3D11DeviceFromDXGIDevice(IDXGIDevice *, IUnknown **obj) {
  if (obj)
    *obj = nullptr;
  return S_FALSE;
}
