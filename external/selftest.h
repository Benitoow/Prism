#pragma once
#include "filter.h"
#include <vector>

// Tests use an off-screen texture with a deliberately bright window border.
namespace selftest {
inline std::vector<UINT> readback(Filter &f, ID3D11Texture2D *t) {
  D3D11_TEXTURE2D_DESC desc;
  t->GetDesc(&desc);
  desc.Usage = D3D11_USAGE_STAGING;
  desc.BindFlags = 0;
  desc.MiscFlags = 0;
  desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
  Tex copy;
  check_hresult(f.d->CreateTexture2D(&desc, nullptr, copy.put()));
  f.c->CopyResource(copy.get(), t);
  std::vector<UINT> result(size_t(desc.Width) * desc.Height);
  D3D11_MAPPED_SUBRESOURCE map{};
  check_hresult(f.c->Map(copy.get(), 0, D3D11_MAP_READ, 0, &map));
  for (UINT y = 0; y < desc.Height; ++y)
    memcpy(result.data() + y * desc.Width,
           static_cast<BYTE *>(map.pData) + y * map.RowPitch, desc.Width * 4);
  f.c->Unmap(copy.get(), 0);
  return result;
}

inline bool match(UINT p, bool bgra) {
  int r = (p >> (bgra ? 16 : 0)) & 255, g = (p >> 8) & 255,
      b = (p >> (bgra ? 0 : 16)) & 255;
  return abs(r - 48) < 24 && abs(g - 180) < 24 && abs(b - 224) < 24;
}
// A second WGC session verifies what the compositor received from Present.
inline bool presented(Filter &f, HWND hwnd,
                      dx::Direct3D11::IDirect3DDevice const &device) {
  auto factory = winrt::get_activation_factory<cap::GraphicsCaptureItem,
                                               IGraphicsCaptureItemInterop>();
  cap::GraphicsCaptureItem item{nullptr};
  check_hresult(factory->CreateForWindow(
      hwnd, winrt::guid_of<cap::GraphicsCaptureItem>(), winrt::put_abi(item)));
  auto pool = cap::Direct3D11CaptureFramePool::CreateFreeThreaded(
      device, dx::DirectXPixelFormat::B8G8R8A8UIntNormalized, 2, item.Size());
  auto session = pool.CreateCaptureSession(item);
  session.IsCursorCaptureEnabled(false);
  session.StartCapture();
  auto time = GetTickCount64();
  bool ok = false;
  while (GetTickCount64() - time < 2000) {
    MSG msg{};
    while (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
      TranslateMessage(&msg);
      DispatchMessageW(&msg);
    }
    auto frame = pool.TryGetNextFrame();
    if (!frame) {
      Sleep(10);
      continue;
    }
    auto access = frame.Surface()
                      .as<Windows::Graphics::DirectX::Direct3D11::
                              IDirect3DDxgiInterfaceAccess>();
    Tex input;
    check_hresult(
        access->GetInterface(__uuidof(ID3D11Texture2D), input.put_void()));
    auto pixels = readback(f, input.get());
    D3D11_TEXTURE2D_DESC desc{};
    input->GetDesc(&desc);
    auto sample = pixels[(desc.Height / 2) * desc.Width + desc.Width / 2];
    printf("Presented BGRA %08x\n", sample);
    if (match(sample, true)) {
      ok = true;
      break;
    }
  }
  session.Close();
  pool.Close();
  return ok;
}
inline bool verify(Filter &owner, bool amd, const wchar_t *dir) {
  Filter f;
  f.d = owner.d;
  f.c = owner.c;
  constexpr UINT w = 160, h = 96, x = 2, y = 3, W = 320, H = 195;
  f.init(w, h, x, y, W, H, 0, amd, dir);
  if (amd && !f.sdk)
    return false;
  auto source = f.make(w + 2 * x, h + 2 * y, DXGI_FORMAT_R8G8B8A8_UNORM);
  auto pattern = [&](UINT offset) {
    std::vector<UINT> data((w + 2 * x) * (h + 2 * y), 0xffffffff);
    for (UINT j = 0; j < h; ++j)
      for (UINT i = 0; i < w; ++i) {
        UINT v = 32;
        if (i > 10 && i < w - 10 && j > 10 && j < h - 10) {
          UINT seed = (i + offset) * 1664525u + j * 1013904223u;
          seed ^= seed >> 16;
          seed *= 2246822519u;
          v = 32 + (seed >> 24) * 3 / 4;
        }
        data[(j + y) * (w + 2 * x) + i + x] = 0xff000000 | v * 0x10101;
      }
    f.c->UpdateSubresource(source.t.get(), 0, nullptr, data.data(),
                           (w + 2 * x) * 4, 0);
  };
  pattern(0);
  float white[] = {1, 1, 1, 1};
  f.c->ClearUnorderedAccessViewFloat(f.screen.uav.get(), white);
  f.draw(source.t.get(), 0);
  auto first = readback(f, f.screen.t.get());
  for (UINT j : {0u, H - 2, H - 1})
    for (UINT i = 0; i < W; ++i)
      if (first[j * W + i] != 0xff000000)
        return false;
  if (!amd) {
    for (UINT j = 1; j <= H - 3; ++j)
      if (first[j * W] != 0xff202020 || first[j * W + W - 1] != 0xff202020)
        return false;
    f.draw(source.t.get(), .75f);
    auto sharp = readback(f, f.screen.t.get());
    size_t changed = 0;
    for (size_t k = 0; k < sharp.size(); ++k)
      changed += sharp[k] != first[k];
    printf("Spatial: borders OK, %zu pixels adjusted\n", changed);
    return changed > 1000;
  }
  auto zero = readback(f, f.motion.t.get());
  if (std::any_of(zero.begin(), zero.end(), [](UINT v) { return v != 0; }))
    return false;
  pattern(4);
  // Deterministic history interval, even under debugger or GPU contention.
  f.last = Filter::Clock::now() - std::chrono::milliseconds(16);
  f.draw(source.t.get(), .25f);
  if (!f.sdk)
    return false;
  auto motion = readback(f, f.motion.t.get());
  unsigned aligned = 0;
  for (UINT j = 16; j < h - 16; j++)
    for (UINT i = 16; i < w - 16; i++)
      // R16G16_FLOAT (+4, 0), current pixel to its previous position.
      aligned += (motion[j * w + i] & 0x7fffffff) == 0x4400u;
  unsigned total = (w - 32) * (h - 32);
  printf("Motion: %u/%u interior vectors (+4,0)\n", aligned, total);
  f.last = Filter::Clock::now() - std::chrono::seconds(1);
  pattern(0);
  f.draw(source.t.get(), .25f);
  auto reset = readback(f, f.motion.t.get());
  return f.sdk && aligned > total * 9 / 10 &&
         std::all_of(reset.begin(), reset.end(), [](UINT v) { return v == 0; });
}
} // namespace selftest
