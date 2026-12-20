#include "runtime.h"
#include <cstdio>
#include <cwchar>
extern "C" IMAGE_DOS_HEADER __ImageBase;
Controls controls;
namespace {
wchar_t folder[MAX_PATH]{}, logPath[MAX_PATH]{};
constexpr const char *names[] = {
#include "exports.inc"
};
FARPROC entries[sizeof(names) / sizeof(*names)]{};
HRESULT WINAPI unavailable() { return E_NOTIMPL; }
thread_local bool loadingChain = false;
bool setup() {
  wchar_t path[MAX_PATH]{};
  auto n = GetSystemDirectoryW(path, MAX_PATH);
  if (!n || n >= MAX_PATH - 12)
    return false;
  wcscat_s(path, L"\\d3d11.dll");
  auto sys = LoadLibraryExW(path, nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
  if (!sys)
    return false;
  for (unsigned i = 1; i < _countof(names); ++i)
    entries[i] = GetProcAddress(sys, names[i]);
  auto self = reinterpret_cast<HMODULE>(&__ImageBase);
  n = GetModuleFileNameW(self, folder, MAX_PATH);
  if (!n || n >= MAX_PATH - 20)
    return true;
  auto slash = wcsrchr(folder, L'\\');
  if (!slash)
    return true;
  slash[1] = 0;
  swprintf_s(path, L"%sgta5up.ini", folder);
  swprintf_s(logPath, L"%sgta5up.log", folder);
  auto read = [&](const wchar_t *k, int fallback) {
    return GetPrivateProfileIntW(L"GTA5Up", k, fallback, path);
  };
  controls.observe = read(L"Observe", 0) == 1;
  controls.sdk = read(L"Backend", 0) == 1;
  controls.jitter = read(L"Jitter", 0) == 1;
  swprintf_s(controls.amd, L"%samd", folder);
  controls.enabled = read(L"Enabled", 0) == 1;
  controls.preset = read(L"Preset", 0) % 4;
  controls.sharpness = min(read(L"SharpnessPercent", 20), 100u) / 100.f;
  const wchar_t *keys[] = {L"ToggleKey", L"PresetKey", L"DebugKey"};
  for (int i = 0; i < 3; i++) {
    auto k = read(keys[i], controls.keys[i]);
    if (k > 0 && k < 255)
      controls.keys[i] = k;
  }
  logLine(controls.observe ? "Observation active, signatures non validees"
                           : "Transmission directe");
  wchar_t lib[MAX_PATH]{};
  if (GetPrivateProfileStringW(L"GTA5Up", L"ProxyLibrary", L"", lib, MAX_PATH,
                               path)) {
    HMODULE chain = nullptr;
    auto ext = wcsrchr(lib, L'.');
    if (ext && !_wcsicmp(ext, L".dll") && !wcspbrk(lib, L"\\/:") &&
        _wcsicmp(lib, L"d3d11.dll") &&
        wcslen(folder) + wcslen(lib) < MAX_PATH) {
      swprintf_s(path, L"%s%s", folder, lib);
      loadingChain = true;
      chain = LoadLibraryExW(path, nullptr,
                             LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
                                 LOAD_LIBRARY_SEARCH_SYSTEM32);
      loadingChain = false;
    }
    if (chain && chain != self) {
      for (unsigned i = 1; i < _countof(names); ++i)
        if (auto p = GetProcAddress(chain, names[i]))
          entries[i] = p;
      logLine("Proxy secondaire charge");
    } else
      logLine("Proxy secondaire indisponible, repli systeme");
  }
  return true;
}
} // namespace
void logLine(const char *line) {
  FILE *f = nullptr;
  if (*logPath && !_wfopen_s(&f, logPath, L"a")) {
    fprintf(f, "%llu %s\n", GetTickCount64(), line);
    fclose(f);
  }
}
void Controls::poll() {
  static bool down[3]{};
  DWORD pid = 0;
  GetWindowThreadProcessId(GetForegroundWindow(), &pid);
  if (pid != GetCurrentProcessId())
    return;
  for (int i = 0; i < 3; i++) {
    bool now = (GetAsyncKeyState(keys[i]) & 0x8000) != 0;
    if (now && !down[i]) {
      if (i == 0)
        enabled = !enabled;
      if (i == 1)
        preset = (preset + 1) % 4;
      if (i == 2)
        view = (view + 1) % 5;
      char s[120];
      sprintf_s(s, "Enabled=%u Preset=%u View=%u (observation)",
                unsigned(enabled), preset.load(), view.load());
      logLine(s);
    }
    down[i] = now;
  }
}
extern "C" FARPROC resolve(unsigned i) {
  if (loadingChain)
    return entries[i] ? entries[i] : reinterpret_cast<FARPROC>(unavailable);
  static const bool ready = setup();
  return ready && entries[i] ? entries[i]
                             : reinterpret_cast<FARPROC>(unavailable);
}
#define COMMON                                                                 \
  IDXGIAdapter *a, D3D_DRIVER_TYPE type, HMODULE software, UINT flags,         \
      const D3D_FEATURE_LEVEL *levels, UINT count, UINT sdk
#define OUTPUT                                                                 \
  ID3D11Device **d, D3D_FEATURE_LEVEL *level, ID3D11DeviceContext **c
extern "C" HRESULT WINAPI proxy_D3D11CreateDevice(COMMON, OUTPUT) {
  auto hr = reinterpret_cast<decltype(&D3D11CreateDevice)>(resolve(22))(
      a, type, software, flags, levels, count, sdk, d, level, c);
  if (SUCCEEDED(hr) && controls.observe)
    observe(d, c, nullptr);
  return hr;
}
extern "C" HRESULT WINAPI proxy_D3D11CreateDeviceAndSwapChain(
    COMMON, const DXGI_SWAP_CHAIN_DESC *desc, IDXGISwapChain **s, OUTPUT) {
  auto hr = reinterpret_cast<decltype(&D3D11CreateDeviceAndSwapChain)>(resolve(
      23))(a, type, software, flags, levels, count, sdk, desc, s, d, level, c);
  if (SUCCEEDED(hr) && controls.observe)
    observe(d, c, s);
  return hr;
}
