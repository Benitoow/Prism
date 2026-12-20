#include <windows.h>
#include <dwmapi.h>
#include <d3d11.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Graphics.Capture.h>
#include <winrt/Windows.Graphics.DirectX.Direct3D11.h>
#include <windows.graphics.capture.interop.h>
#include <windows.graphics.directx.direct3d11.interop.h>
#include "upscale/IUpscaler.h"
#include "PREPARE.h"
#include "SPATIAL.h"
#include "RESOLVE.h"
#include <cstdio>
#include <filesystem>
#include <algorithm>
namespace cap = winrt::Windows::Graphics::Capture;
namespace dx = winrt::Windows::Graphics::DirectX;
using winrt::check_hresult;
using winrt::com_ptr;
using Tex = com_ptr<ID3D11Texture2D>;
struct Surface {
  Tex t;
  com_ptr<ID3D11ShaderResourceView> srv;
  com_ptr<ID3D11UnorderedAccessView> uav;
};
struct Filter {
  com_ptr<ID3D11Device> d;
  com_ptr<ID3D11DeviceContext> c;
  com_ptr<ID3D11Buffer> params;
  com_ptr<ID3D11SamplerState> sampler;
  com_ptr<ID3D11ComputeShader> prep, resolve, spatial;
  Surface history, color, depth, motion, output, screen;
  std::unique_ptr<up::IUpscaler> sdk;
  up::Size size{};
  UINT width, height;
  ULONGLONG last = 0;
  Surface make(UINT w, UINT h, DXGI_FORMAT fmt) {
    Surface s;
    D3D11_TEXTURE2D_DESC desc{w,
                              h,
                              1,
                              1,
                              fmt,
                              {1, 0},
                              D3D11_USAGE_DEFAULT,
                              D3D11_BIND_SHADER_RESOURCE |
                                  D3D11_BIND_UNORDERED_ACCESS};
    check_hresult(d->CreateTexture2D(&desc, nullptr, s.t.put()));
    check_hresult(d->CreateShaderResourceView(s.t.get(), nullptr, s.srv.put()));
    check_hresult(
        d->CreateUnorderedAccessView(s.t.get(), nullptr, s.uav.put()));
    return s;
  }
  void init(UINT w, UINT h, UINT x, UINT y, UINT W, UINT H, bool useSdk,
            const wchar_t *dir) {
    width = W;
    height = H;
    float scale = std::min(float(W) / w, float(H) / h);
    UINT a = std::min(W, UINT(w * scale + .5f)),
         b = std::min(H, UINT(h * scale + .5f));
    size = {w, h, a, b};
    UINT data[] = {w, h, a, b, x, y, (W - a) / 2, (H - b) / 2};
    printf("%ux%u -> %ux%u\n", w, h, a, b);
    D3D11_BUFFER_DESC cb{sizeof(data), D3D11_USAGE_IMMUTABLE,
                         D3D11_BIND_CONSTANT_BUFFER};
    D3D11_SUBRESOURCE_DATA sub{data};
    check_hresult(d->CreateBuffer(&cb, &sub, params.put()));
    D3D11_SAMPLER_DESC sd{};
    sd.Filter = D3D11_FILTER_MIN_MAG_MIP_LINEAR;
    sd.AddressU = sd.AddressV = sd.AddressW = D3D11_TEXTURE_ADDRESS_CLAMP;
    sd.ComparisonFunc = D3D11_COMPARISON_NEVER;
    check_hresult(d->CreateSamplerState(&sd, sampler.put()));
    check_hresult(d->CreateComputeShader(SPATIAL_cs, sizeof(SPATIAL_cs),
                                         nullptr, spatial.put()));
    screen = make(W, H, DXGI_FORMAT_R8G8B8A8_UNORM);
    if (!useSdk)
      return;
    sdk = up::makeSdk(dir);
    if (!sdk->init(d.get(), size)) {
      puts("SDK indisponible. Repli spatial.");
      sdk.reset();
      return;
    }
    printf("AMD SDK %s\n", sdk->provider());
    check_hresult(d->CreateComputeShader(PREPARE_cs, sizeof(PREPARE_cs),
                                         nullptr, prep.put()));
    check_hresult(d->CreateComputeShader(RESOLVE_cs, sizeof(RESOLVE_cs),
                                         nullptr, resolve.put()));
    history = make(w, h, DXGI_FORMAT_R16G16B16A16_FLOAT);
    color = make(w, h, DXGI_FORMAT_R16G16B16A16_FLOAT);
    depth = make(w, h, DXGI_FORMAT_R32_FLOAT);
    motion = make(w, h, DXGI_FORMAT_R16G16_FLOAT);
    output = make(a, b, DXGI_FORMAT_R16G16B16A16_FLOAT);
    float z[] = {.5f, .5f, .5f, 1};
    c->ClearUnorderedAccessViewFloat(depth.uav.get(), z);
    c->ClearUnorderedAccessViewFloat(history.uav.get(), z);
  }
  void pass(ID3D11ComputeShader *shader, ID3D11ShaderResourceView *src,
            bool prepare = false) {
    ID3D11ShaderResourceView *views[] = {src,
                                         prepare ? history.srv.get() : nullptr};
    ID3D11UnorderedAccessView *targets[] = {
        prepare ? color.uav.get() : screen.uav.get(),
        prepare ? motion.uav.get() : nullptr};
    auto cb = params.get();
    auto sm = sampler.get();
    c->CSSetShader(shader, nullptr, 0);
    c->CSSetConstantBuffers(0, 1, &cb);
    c->CSSetSamplers(0, 1, &sm);
    c->CSSetShaderResources(0, 2, views);
    c->CSSetUnorderedAccessViews(0, 2, targets, nullptr);
    c->Dispatch(((prepare ? size.w : width) + 7) / 8,
                ((prepare ? size.h : height) + 7) / 8, 1);
    c->ClearState();
  }
  void draw(ID3D11Texture2D *input) {
    com_ptr<ID3D11ShaderResourceView> source;
    check_hresult(d->CreateShaderResourceView(input, nullptr, source.put()));
    if (sdk) {
      pass(prep.get(), source.get(), true);
      auto now = GetTickCount64();
      auto elapsed = now - last;
      up::Frame f{c.get(), color.t.get(), depth.t.get(), motion.t.get(),
                  output.t.get()};
      f.ms = std::clamp(float(elapsed), 1.f, 100.f);
      f.reset = !last || elapsed > 100;
      last = now;
      if (sdk->dispatch(f)) {
        pass(resolve.get(), output.srv.get());
        std::swap(history, color);
        return;
      }
      puts("Dispatch refuse. Repli spatial.");
      sdk.reset();
    }
    pass(spatial.get(), source.get());
  }
};
int run(bool test, bool amd, const wchar_t *dir) {
  SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
  winrt::init_apartment();
  HWND src = nullptr;
  if (test) {
    src = CreateWindowExW(WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW, L"STATIC", L"",
                          WS_POPUP | SS_WHITERECT, 0, 0, 160, 96, nullptr,
                          nullptr, nullptr, nullptr);
    ShowWindow(src, SW_SHOWNOACTIVATE);
    UpdateWindow(src);
  } else {
    puts("Prism 0.1 | Placez la fenetre cible au premier plan puis "
         "Ctrl+Alt+F11. Ctrl+Alt+F12 quitte.");
    if (!RegisterHotKey(nullptr, 1, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT,
                        VK_F11) ||
        !RegisterHotKey(nullptr, 2, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT,
                        VK_F12))
      return 2;
    MSG msg{};
    while (GetMessageW(&msg, nullptr, 0, 0) > 0) {
      if (msg.message == WM_HOTKEY) {
        if (msg.wParam == 2)
          return 0;
        src = GetForegroundWindow();
        break;
      }
    }
  }
  if (!src || src == GetConsoleWindow() ||
      !cap::GraphicsCaptureSession::IsSupported())
    return 3;
  RECT client{}, bounds{};
  GetClientRect(src, &client);
  POINT corner{};
  ClientToScreen(src, &corner);
  check_hresult(DwmGetWindowAttribute(src, DWMWA_EXTENDED_FRAME_BOUNDS, &bounds,
                                      sizeof(bounds)));
  MONITORINFO mon{sizeof(mon)};
  GetMonitorInfoW(MonitorFromWindow(src, MONITOR_DEFAULTTONEAREST), &mon);
  auto r = mon.rcMonitor;
  UINT W = test ? 320 : r.right - r.left, H = test ? 192 : r.bottom - r.top;
  Filter f;
  check_hresult(D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr,
                                  D3D11_CREATE_DEVICE_BGRA_SUPPORT, nullptr, 0,
                                  D3D11_SDK_VERSION, f.d.put(), nullptr,
                                  f.c.put()));
  auto factory = winrt::get_activation_factory<cap::GraphicsCaptureItem,
                                               IGraphicsCaptureItemInterop>();
  cap::GraphicsCaptureItem item{nullptr};
  check_hresult(factory->CreateForWindow(
      src, winrt::guid_of<cap::GraphicsCaptureItem>(), winrt::put_abi(item)));
  auto dims = item.Size();
  int x = corner.x - bounds.left, y = corner.y - bounds.top;
  if (client.right <= 0 || client.bottom <= 0 || x < 0 || y < 0 ||
      x + client.right > dims.Width || y + client.bottom > dims.Height) {
    puts("Dimensions incompatibles.");
    return 4;
  }
  f.init(client.right, client.bottom, x, y, W, H, amd, dir);
  auto dev = f.d.as<IDXGIDevice>();
  winrt::com_ptr<IInspectable> inspect;
  check_hresult(CreateDirect3D11DeviceFromDXGIDevice(dev.get(), inspect.put()));
  auto pool = cap::Direct3D11CaptureFramePool::CreateFreeThreaded(
      inspect.as<dx::Direct3D11::IDirect3DDevice>(),
      dx::DirectXPixelFormat::B8G8R8A8UIntNormalized, 2, dims);
  auto session = pool.CreateCaptureSession(item);
  session.IsCursorCaptureEnabled(false);
  com_ptr<IDXGISwapChain> swap;
  HWND overlay = nullptr;
  {
    overlay = CreateWindowExW(WS_EX_NOACTIVATE | (test ? 0 : WS_EX_TOPMOST) |
                                  WS_EX_LAYERED | WS_EX_TRANSPARENT |
                                  WS_EX_TOOLWINDOW,
                              L"STATIC", L"Prism", WS_POPUP, r.left, r.top, W,
                              H, nullptr, nullptr, nullptr, nullptr);
    if (!overlay || !SetLayeredWindowAttributes(overlay, 0, 255, LWA_ALPHA))
      return 5;
    com_ptr<IDXGIAdapter> adapter;
    check_hresult(dev->GetAdapter(adapter.put()));
    com_ptr<IDXGIFactory> dxgi;
    check_hresult(adapter->GetParent(__uuidof(IDXGIFactory), dxgi.put_void()));
    DXGI_SWAP_CHAIN_DESC sc{};
    sc.BufferDesc = {W, H, {0, 1}, DXGI_FORMAT_R8G8B8A8_UNORM};
    sc.BufferCount = 2;
    sc.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
    sc.SampleDesc.Count = 1;
    sc.Windowed = TRUE;
    sc.OutputWindow = overlay;
    sc.SwapEffect = DXGI_SWAP_EFFECT_FLIP_DISCARD;
    check_hresult(dxgi->CreateSwapChain(f.d.get(), &sc, swap.put()));
  }
  session.StartCapture();
  auto time = GetTickCount64();
  int count = 0;
  bool running = true;
  while (running && IsWindow(src)) {
    MSG msg{};
    while (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
      if (msg.message == WM_HOTKEY && msg.wParam == 2)
        running = false;
      TranslateMessage(&msg);
      DispatchMessageW(&msg);
    }
    if (!running || (!test && (GetForegroundWindow() != src || IsIconic(src))))
      break;
    if (GetTickCount64() - time > 5000) {
      puts("Capture interrompue.");
      break;
    }
    auto frame = pool.TryGetNextFrame();
    if (!frame) {
      Sleep(3);
      continue;
    }
    if (frame.ContentSize() != dims) {
      puts("Taille modifiee. Relancer Prism.");
      break;
    }
    auto access = frame.Surface()
                      .as<Windows::Graphics::DirectX::Direct3D11::
                              IDirect3DDxgiInterfaceAccess>();
    Tex input;
    check_hresult(
        access->GetInterface(__uuidof(ID3D11Texture2D), input.put_void()));
    f.draw(input.get());
    time = GetTickCount64();
    ++count;
    Tex back;
    check_hresult(
        swap->GetBuffer(0, __uuidof(ID3D11Texture2D), back.put_void()));
    f.c->CopyResource(back.get(), f.screen.t.get());
    if (count == 1 && !test)
      ShowWindow(overlay, SW_SHOWNOACTIVATE);
    check_hresult(swap->Present(1, 0));
    if (test) {
      if (count == 1) {
        InvalidateRect(src, nullptr, TRUE);
        UpdateWindow(src);
        continue;
      }
      D3D11_TEXTURE2D_DESC desc;
      f.screen.t->GetDesc(&desc);
      desc.Usage = D3D11_USAGE_STAGING;
      desc.BindFlags = 0;
      desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
      Tex stage;
      check_hresult(f.d->CreateTexture2D(&desc, nullptr, stage.put()));
      f.c->CopyResource(stage.get(), f.screen.t.get());
      D3D11_MAPPED_SUBRESOURCE m{};
      check_hresult(f.c->Map(stage.get(), 0, D3D11_MAP_READ, 0, &m));
      unsigned red = static_cast<BYTE *>(m.pData)[96 * m.RowPitch + 160 * 4];
      f.c->Unmap(stage.get(), 0);
      printf("WGC red=%u\n", red);
      if (red < 185 || (amd && !f.sdk))
        return 7;
      break;
    }
  }
  session.Close();
  pool.Close();
  if (overlay)
    DestroyWindow(overlay);
  if (test)
    DestroyWindow(src);
  return count < (test ? 2 : 1) ? 6 : 0;
}
int wmain(int argc, wchar_t **argv) {
  bool test = false, amd = false;
  wchar_t exe[MAX_PATH]{};
  GetModuleFileNameW(nullptr, exe, MAX_PATH);
  auto dir = std::filesystem::path(exe).parent_path() / L"amd";
  for (int i = 1; i < argc; ++i) {
    std::wstring arg = argv[i];
    if (arg == L"--test")
      test = true;
    else if (arg == L"--amd")
      amd = true;
    else if (arg == L"--runtime" && i + 1 < argc)
      dir = argv[++i];
    else
      return 1;
  }
  try {
    return run(test, amd, dir.c_str());
  } catch (winrt::hresult_error const &e) {
    fprintf(stderr, "HRESULT %08x %ls\n", unsigned(e.code().value),
            e.message().c_str());
    return 8;
  }
}
