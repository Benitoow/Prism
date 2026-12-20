#include "selftest.h"
#include "hint.h"
#include <cwchar>
#include <cstdlib>

struct Options {
  bool test = false, amd = false, upscaleProbe = false;
  HWND probe = nullptr;
  std::filesystem::path dir;
  unsigned strength = 1;
  float sharpness() const { return strength * .25f; }
  bool interactive() const { return !test && !probe; }
};

struct Window {
  HWND h{};
  ~Window() {
    if (h)
      DestroyWindow(h);
  }
};
enum class Action { Wait, Quit, Restart };
enum Key { Stop = 2, Toggle = 1, Mode = 3, Strength = 4 };
struct Report {
  unsigned frames = 0, nonBlack = 0, changes = 0;
  std::array<UINT, 144> previous{};
  bool sample(Filter &f, bool test) {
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
    unsigned lit = 0, delta = 0;
    for (unsigned y = 0; y < 9; y++)
      for (unsigned x = 0; x < 16; x++) {
        auto row = static_cast<BYTE *>(m.pData) +
                   (2 * y + 1) * desc.Height / 18 * m.RowPitch;
        auto pixel =
            reinterpret_cast<UINT *>(row)[(2 * x + 1) * desc.Width / 32] &
            0xffffff;
        if ((pixel & 0xf0f0f0) != 0)
          ++lit;
        unsigned i = y * 16 + x;
        if (pixel != previous[i])
          ++delta;
        previous[i] = pixel;
      }
    f.c->Unmap(stage.get(), 0);
    if (lit)
      ++nonBlack;
    if (frames && delta)
      ++changes;
    ++frames;
    return !test || selftest::match(previous[72], false);
  }
};

int session(HWND src, Options &o, Action &action) {
  bool test = o.test;

  if (!src || !IsWindow(src) || IsIconic(src) || src == GetConsoleWindow() ||
      !cap::GraphicsCaptureSession::IsSupported())
    return 3;
  RECT client{}, bounds{};
  GetClientRect(src, &client);
  POINT corner{};
  ClientToScreen(src, &corner);
  check_hresult(DwmGetWindowAttribute(src, DWMWA_EXTENDED_FRAME_BOUNDS, &bounds,
                                      sizeof(bounds)));
  MONITORINFO mon{sizeof(mon)};
  auto monitor = MonitorFromWindow(src, MONITOR_DEFAULTTONEAREST);
  if (!GetMonitorInfoW(monitor, &mon))
    return 4;
  auto r = mon.rcMonitor;
  UINT W = test ? 320 : r.right - r.left, H = test ? 192 : r.bottom - r.top;
  if (o.upscaleProbe) {
    W = UINT(client.right) * 3 / 2;
    H = UINT(client.bottom) * 3 / 2;
    if (W > 3840 || H > 2400)
      return 4;
  }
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

  f.init(client.right, client.bottom, x, y, W, H, o.sharpness(), o.amd,
         o.dir.c_str());
  auto dev = f.d.as<IDXGIDevice>();
  winrt::com_ptr<IInspectable> inspect;
  check_hresult(CreateDirect3D11DeviceFromDXGIDevice(dev.get(), inspect.put()));
  auto pool = cap::Direct3D11CaptureFramePool::CreateFreeThreaded(
      inspect.as<dx::Direct3D11::IDirect3DDevice>(),
      dx::DirectXPixelFormat::B8G8R8A8UIntNormalized, 2, dims);
  auto session = pool.CreateCaptureSession(item);
  session.IsCursorCaptureEnabled(false);
  com_ptr<IDXGISwapChain> swap;
  Window host;
  HWND overlay = nullptr;
  {
    host.h = overlay = CreateWindowExW(
        WS_EX_NOACTIVATE | (o.interactive() ? WS_EX_TOPMOST : 0) |
            WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW,
        L"STATIC", L"Prism", WS_POPUP, r.left, r.top, W, H, nullptr, nullptr,
        nullptr, nullptr);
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

  Hint hint;
  bool indicate = o.interactive();
  session.StartCapture();
  auto time = GetTickCount64(), start = time;
  int count = 0;
  Report report;
  bool valid = true;
  while (IsWindow(src)) {
    MSG msg{};
    hint.tick();
    bool stop = false;
    while (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
      if (msg.message == WM_HOTKEY) {
        if (msg.wParam == Stop) {
          action = Action::Quit;
          stop = true;
          break;
        }
        if (msg.wParam == Toggle) {
          stop = true;
          break;
        }
        if (msg.wParam == Mode) {
          o.amd = !o.amd;
          action = Action::Restart;
          stop = true;
          break;
        }
        if (msg.wParam == Strength) {
          o.strength = (o.strength + 1) % 4;
          indicate = true;
          printf("Nettete %u%%\n", o.strength * 25);
        }
      }
      TranslateMessage(&msg);
      DispatchMessageW(&msg);
    }
    if (stop || IsIconic(src) ||
        (o.interactive() && GetForegroundWindow() != src))
      break;
    if (o.interactive() &&
        MonitorFromWindow(src, MONITOR_DEFAULTTONEAREST) != monitor) {
      action = Action::Restart;
      break;
    }
    if (GetTickCount64() - time > 5000 ||
        (o.probe && GetTickCount64() - start > 6000)) {
      puts("Capture interrompue.");
      break;
    }
    auto frame = pool.TryGetNextFrame();
    if (!frame) {
      Sleep(3);
      continue;
    }
    // Discard one stale frame without starving the render loop on busy GPUs.
    if (auto fresh = pool.TryGetNextFrame())
      frame = std::move(fresh);
    if (frame.ContentSize() != dims) {
      action = Action::Restart;
      break;
    }
    auto access = frame.Surface()
                      .as<Windows::Graphics::DirectX::Direct3D11::
                              IDirect3DDxgiInterfaceAccess>();
    Tex input;
    check_hresult(
        access->GetInterface(__uuidof(ID3D11Texture2D), input.put_void()));
    bool wasSdk = bool(f.sdk);
    f.draw(input.get(), o.sharpness());
    if (wasSdk && !f.sdk)
      indicate = o.interactive();
    time = GetTickCount64();
    ++count;
    Tex back;
    check_hresult(
        swap->GetBuffer(0, __uuidof(ID3D11Texture2D), back.put_void()));
    f.c->CopyResource(back.get(), f.screen.t.get());
    if (count == 1 && test)
      SetWindowPos(overlay, HWND_BOTTOM, 0, 0, 0, 0,
                   SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW);
    if (count == 1 && o.interactive())
      ShowWindow(overlay, SW_SHOWNOACTIVATE);
    check_hresult(swap->Present(1, 0));
    if (indicate) {
      hint.show(overlay, r, f.sdk ? f.sdk->provider() : nullptr,
                o.amd && !f.sdk, o.strength * 25, f.size);
      indicate = false;
    }

    if (!o.interactive()) {
      valid = report.sample(f, test) && valid;
      if (test && count == 1) {
        InvalidateRect(src, nullptr, TRUE);
        UpdateWindow(src);
      }
      if (count >= (test ? 2 : 6))
        break;
    }
  }
  session.Close();
  pool.Close();
  if (!o.interactive()) {
    printf("WGC frames=%u nonblack=%u changing=%u mode=%s\n", report.frames,
           report.nonBlack, report.changes,
           f.sdk ? f.sdk->provider() : "spatial");
    if (test && valid && (!o.amd || f.sdk))
      valid = selftest::presented(
                  f, overlay, inspect.as<dx::Direct3D11::IDirect3DDevice>()) &&
              selftest::verify(f, o.amd, o.dir.c_str());
    return valid && report.frames == (test ? 2u : 6u) && report.nonBlack &&
                   (!o.amd || f.sdk)
               ? 0
               : 7;
  }
  return 0;
}

int run(Options &o) {
  SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
  winrt::init_apartment();
  Action action = Action::Wait;
  if (o.probe)
    return session(o.probe, o, action);
  if (o.test) {
    WNDCLASSW fixture{};
    fixture.hInstance = GetModuleHandleW(nullptr);
    fixture.lpfnWndProc = DefWindowProcW;
    fixture.lpszClassName = L"PrismTest";
    fixture.hbrBackground = CreateSolidBrush(RGB(48, 180, 224));
    if (!RegisterClassW(&fixture))
      return 9;
    Window source;
    source.h = CreateWindowExW(
        WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW, fixture.lpszClassName, L"",
        WS_POPUP, 0, 0, 160, 96, nullptr, nullptr, fixture.hInstance, nullptr);
    if (!source.h)
      return 9;
    SetWindowPos(source.h, HWND_BOTTOM, 0, 0, 0, 0,
                 SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW);
    UpdateWindow(source.h);
    return session(source.h, o, action);
  }
  puts("PRISM  0.2   /   Ctrl + Alt\nF11  Afficher ou masquer    F12  "
       "Quitter\nF10  Spatial ou AMD         F9   Nettete");
  for (auto [id, key] : {std::pair{Toggle, VK_F11},
                         {Stop, VK_F12},
                         {Mode, VK_F10},
                         {Strength, VK_F9}}) {
    if (!RegisterHotKey(nullptr, id, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT,
                        key)) {
      printf("Raccourci indisponible F%d. Fermez toute autre instance.\n",
             key - VK_F1 + 1);
      return 2;
    }
  }
  HWND src{};
  while (action != Action::Quit) {
    if (action == Action::Wait) {
      printf("En attente | %s | nettete %u%%\n", o.amd ? "AMD" : "Spatial",
             o.strength * 25);
      MSG msg{};
      if (GetMessageW(&msg, nullptr, WM_HOTKEY, WM_HOTKEY) <= 0 ||
          msg.wParam == Stop)
        break;
      if (msg.wParam == Mode) {
        o.amd = !o.amd;
        continue;
      }
      if (msg.wParam == Strength) {
        o.strength = (o.strength + 1) % 4;
        continue;
      }
      src = GetForegroundWindow();
    } else {
      Sleep(200);
      if (!IsWindow(src) || GetForegroundWindow() != src) {
        action = Action::Wait;
        continue;
      }
    }
    action = Action::Wait;
    try {
      auto code = session(src, o, action);
      if (code)
        printf("Fenetre indisponible (%d).\n", code);
    } catch (winrt::hresult_error const &e) {
      printf("Capture impossible (%08x).\n", unsigned(e.code().value));
    }
  }
  return 0;
}
int wmain(int argc, wchar_t **argv) {
  Options o;
  wchar_t exe[MAX_PATH]{};
  GetModuleFileNameW(nullptr, exe, MAX_PATH);
  o.dir = std::filesystem::path(exe).parent_path() / L"amd";
  for (int i = 1; i < argc; i++) {
    std::wstring arg = argv[i];
    if (arg == L"--test")
      o.test = true;
    else if (arg == L"--amd")
      o.amd = true;
    else if (arg == L"--runtime" && i + 1 < argc)
      o.dir = std::filesystem::absolute(argv[++i]);
    else if ((arg == L"--probe" || arg == L"--probe-150") && i + 1 < argc) {
      o.upscaleProbe = arg == L"--probe-150";
      o.probe = reinterpret_cast<HWND>(wcstoull(argv[++i], nullptr, 10));
      if (!o.probe)
        return 1;
    } else
      return 1;
  }
  if (o.test && o.probe)
    return 1;
  try {
    return run(o);
  } catch (winrt::hresult_error const &e) {
    fprintf(stderr, "HRESULT %08x %ls\n", unsigned(e.code().value),
            e.message().c_str());
    return 8;
  }
}
