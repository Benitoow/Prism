#include "selftest.h"
#include "hint.h"
#include "record.h"
#include <atomic>
#include <cwchar>
#include <cstdlib>

struct Options {
  bool test = false, amd = false, upscaleProbe = false;
  HWND probe = nullptr, observe = nullptr;
  unsigned seconds = 0;
  std::filesystem::path dir, log;
  unsigned strength = 1;
  float sharpness() const { return strength * .25f; }
  bool interactive() const { return !test && !probe && !observe; }
};

struct Window {
  HWND h{};
  ~Window() {
    if (h)
      DestroyWindow(h);
  }
};
enum class Action { Wait, Quit, Restart };
enum Key { Stop = 2, Toggle = 1, Mode = 3, Strength = 4, Record = 5 };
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

RECT monitorRect(HWND window) {
  MONITORINFO info{sizeof(info)};
  GetMonitorInfoW(MonitorFromWindow(window, MONITOR_DEFAULTTONEAREST), &info);
  return info.rcMonitor;
}
// Starts or stops recording the window. Projection continues either way.
void toggleRecording(Recorder &recorder, HWND window, Hint &hint, HWND owner) {
  const wchar_t *state = L"Recording stopped";
  if (recorder.active())
    recorder.stop();
  else {
    auto path = Recorder::automaticPath();
    bool ok = recorder.start(window, path);
    state = ok ? L"Recording" : L"Recording unavailable";
    if (ok)
      printf("Recording to %ls\n", path.c_str());
  }
  if (!recorder.active())
    printf("%ls\n", state);
  hint.note(owner, window, monitorRect(window),
            std::wstring(L"Prism    /    ") + state,
            L"Ctrl + Alt + F8 to toggle");
}

int session(HWND src, Options &o, Action &action, Recorder &recorder) {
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
    puts("Unsupported dimensions.");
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
  // Capture timestamps name the target composition, which can be in the future.
  // Arrival time isolates the delay added by the loop below.
  auto arrival = std::make_shared<std::atomic<LONGLONG>>(ticks());
  pool.FrameArrived([arrival](auto &&, auto &&) { *arrival = ticks(); });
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
  GpuTimer timer;
  auto describe = [&] {
    if (recorder.active())
      recorder.line(R"({"k":"on","t":%.3f,"mode":"%s","w":%u,"h":%u,)"
                    R"("ow":%u,"oh":%u,"sharp":%u})",
                    recorder.time(ticks()),
                    f.sdk ? f.sdk->provider() : "spatial", f.size.w, f.size.h,
                    f.size.outW, f.size.outH, o.strength * 25);
  };
  auto collect = [&] {
    for (GpuTimer::Result g; timer.next(g);)
      if (g.valid)
        recorder.line(R"({"k":"g","id":%u,"prep":%.4f,"sdk":%.4f,)"
                      R"("scale":%.4f,"copy":%.4f})",
                      g.id, g.ms[0], g.ms[1], g.ms[2], g.ms[3]);
  };
  describe();
  while (IsWindow(src)) {
    MSG msg{};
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
          printf("Sharpness %u%%\n", o.strength * 25);
          describe();
        }
        if (msg.wParam == Record) {
          toggleRecording(recorder, src, hint, overlay);
          describe();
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
        (o.probe &&
         GetTickCount64() - start > (o.seconds ? o.seconds * 1000ull : 6000))) {
      if (!o.seconds)
        puts("Capture stopped.");
      break;
    }
    auto frame = pool.TryGetNextFrame();
    if (!frame) {
      Sleep(3);
      continue;
    }
    // Discard one stale frame without starving the render loop on busy GPUs.
    bool skipped = false;
    if (auto fresh = pool.TryGetNextFrame()) {
      frame = std::move(fresh);
      skipped = true;
    }
    LONGLONG arrived = *arrival, acquired = ticks();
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
    bool wasSdk = bool(f.sdk), recording = recorder.active();
    time = GetTickCount64();
    ++count;
    if (recording)
      timer.begin(f.d.get(), f.c.get(), count);
    f.draw(input.get(), o.sharpness(), &timer);
    timer.mark(GpuTimer::Scaled);
    if (wasSdk && !f.sdk) {
      indicate = o.interactive();
      describe();
    }
    Tex back;
    check_hresult(
        swap->GetBuffer(0, __uuidof(ID3D11Texture2D), back.put_void()));
    f.c->CopyResource(back.get(), f.screen.t.get());
    timer.end();
    auto drawn = ticks();
    if (count == 1 && test)
      SetWindowPos(overlay, HWND_BOTTOM, 0, 0, 0, 0,
                   SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW);
    if (count == 1 && o.interactive())
      ShowWindow(overlay, SW_SHOWNOACTIVATE);
    check_hresult(swap->Present(1, 0));
    if (recording) {
      auto presented = ticks();
      UINT last = 0;
      DXGI_FRAME_STATISTICS shown{};
      swap->GetLastPresentCount(&last);
      if (FAILED(swap->GetFrameStatistics(&shown)))
        shown = {};
      // "shown" describes the newest image on screen, usually an older frame.
      recorder.line(
          R"({"k":"f","id":%d,"t":%.3f,"arr":%.3f,"cap":%.3f,"skip":%d,)"
          R"("draw":%.3f,)"
          R"("wait":%.3f,"fsr":%.3f,"pres":%.3f,"pc":%u,"sc":%u,"st":%.3f,)"
          R"("behind":%u})",
          count, recorder.time(acquired), recorder.time(arrived),
          recorder.time(frame.SystemRelativeTime()), skipped,
          milliseconds(drawn - acquired), f.sdkMs, f.sdk ? f.sdk->gpuMs() : 0.f,
          milliseconds(presented - drawn), last, shown.PresentCount,
          shown.PresentCount ? recorder.time(shown.SyncQPCTime.QuadPart) : 0.,
          shown.SyncRefreshCount - shown.PresentRefreshCount);
      collect();
    }
    if (indicate) {
      hint.show(overlay, r, f.sdk ? f.sdk->provider() : nullptr,
                o.amd && !f.sdk, o.strength * 25, f.size);
      indicate = false;
    }

    if (!o.interactive()) {
      if (count <= 6)
        valid = report.sample(f, test) && valid;
      if (test && count == 1) {
        InvalidateRect(src, nullptr, TRUE);
        UpdateWindow(src);
      }
      if (!o.seconds && count >= (test ? 2 : 6))
        break;
    }
  }
  session.Close();
  pool.Close();
  if (recorder.active()) {
    f.c->Flush();
    Sleep(30);
    collect();
  }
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
  Recorder recorder;
  auto record = [&](HWND window) {
    if (o.log.empty() || recorder.start(window, o.log))
      return true;
    puts("Recording unavailable.");
    return false;
  };
  if (o.observe) {
    if (o.log.empty())
      o.log = Recorder::automaticPath();
    if (!record(o.observe))
      return 3;
    printf("Recording to %ls\n", o.log.c_str());
    auto end = GetTickCount64() + (o.seconds ? o.seconds : 60) * 1000ull;
    while (GetTickCount64() < end && IsWindow(o.observe))
      Sleep(100);
    return 0;
  }
  if (o.probe)
    return record(o.probe) ? session(o.probe, o, action, recorder) : 3;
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
    return record(source.h) ? session(source.h, o, action, recorder) : 9;
  }
  puts("PRISM  0.2   /   Ctrl + Alt\nF11  Show or hide    F12  "
       "Quit\nF10  Spatial or AMD         F9   Sharpness\nF8   Record");
  for (auto [id, key] : {std::pair{Toggle, VK_F11},
                         {Stop, VK_F12},
                         {Mode, VK_F10},
                         {Strength, VK_F9},
                         {Record, VK_F8}}) {
    if (!RegisterHotKey(nullptr, id, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT,
                        key)) {
      printf("F%d shortcut unavailable. Close other instances.\n",
             key - VK_F1 + 1);
      return 2;
    }
  }
  // Closing the console skips destructors. Windows would keep the trace alive.
  SetConsoleCtrlHandler(
      [](DWORD) -> BOOL {
        Recorder::stopTrace();
        return FALSE;
      },
      TRUE);
  Hint hint;
  HWND src{};
  while (action != Action::Quit) {
    if (action == Action::Wait) {
      printf("Ready | %s | sharpness %u%%\n", o.amd ? "AMD" : "Spatial",
             o.strength * 25);
      MSG msg{};
      BOOL received;
      while ((received = GetMessageW(&msg, nullptr, 0, 0)) > 0 &&
             msg.message != WM_HOTKEY)
        DispatchMessageW(&msg);
      if (received <= 0 || msg.wParam == Stop)
        break;
      if (msg.wParam == Record) {
        auto window = GetForegroundWindow();
        if (window && (recorder.active() || window != GetConsoleWindow()))
          toggleRecording(recorder, window, hint, nullptr);
        continue;
      }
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
      auto code = session(src, o, action, recorder);
      if (code)
        printf("Window unavailable (%d).\n", code);
    } catch (winrt::hresult_error const &e) {
      printf("Capture failed (%08x).\n", unsigned(e.code().value));
    }
    if (recorder.active())
      recorder.line(R"({"k":"off","t":%.3f})", recorder.time(ticks()));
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
    } else if (arg == L"--observe" && i + 1 < argc) {
      o.observe = reinterpret_cast<HWND>(wcstoull(argv[++i], nullptr, 10));
      if (!o.observe)
        return 1;
    } else if (arg == L"--seconds" && i + 1 < argc) {
      o.seconds = wcstoul(argv[++i], nullptr, 10);
      if (!o.seconds || o.seconds > 86400)
        return 1;
    } else if (arg == L"--log" && i + 1 < argc)
      o.log = std::filesystem::absolute(argv[++i]);
    else
      return 1;
  }
  if (o.test + bool(o.probe) + bool(o.observe) > 1 || (o.test && o.seconds) ||
      (o.interactive() && (o.seconds || !o.log.empty())))
    return 1;
  try {
    return run(o);
  } catch (winrt::hresult_error const &e) {
    fprintf(stderr, "HRESULT %08x %ls\n", unsigned(e.code().value),
            e.message().c_str());
    return 8;
  }
}
