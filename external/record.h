#pragma once
#include "timing.h"
#include <evntcons.h>
#include <evntrace.h>
#include <pdh.h>
#include <pdhmsg.h>
#include <tlhelp32.h>
#include <algorithm>
#include <chrono>
#include <condition_variable>
#include <cstdarg>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <mutex>
#include <string>
#include <thread>
#include <unordered_map>
#include <vector>

// Opt-in JSON Lines recorder. It reads system counters and DXGI present events
// that Windows publishes. It never opens, reads or modifies the game process.
// Window titles, paths and images stay out of the file.
class Recorder {
  struct Counters {
    PDH_HQUERY query{};
    PDH_HCOUNTER gpu{}, memory{}, load{}, clock{};
    std::vector<BYTE> storage;
    Counters() {
      if (PdhOpenQueryW(nullptr, 0, &query))
        return;
      auto add = [&](const wchar_t *path, PDH_HCOUNTER &counter) {
        if (PdhAddEnglishCounterW(query, path, 0, &counter))
          counter = nullptr;
      };
      add(L"\\GPU Engine(*)\\Utilization Percentage", gpu);
      // Per-process dedicated usage overcounts. The adapter total is reliable.
      add(L"\\GPU Adapter Memory(*)\\Dedicated Usage", memory);
      add(L"\\Processor Information(_Total)\\% Processor Utility", load);
      add(L"\\Processor Information(_Total)\\% Processor Performance", clock);
      PdhCollectQueryData(query);
    }
    ~Counters() {
      if (query)
        PdhCloseQuery(query);
    }
    template <class F> void each(PDH_HCOUNTER counter, F f) {
      constexpr DWORD format = PDH_FMT_DOUBLE | PDH_FMT_NOCAP100;
      DWORD size = 0, count = 0;
      if (!counter ||
          PdhGetFormattedCounterArrayW(counter, format, &size, &count,
                                       nullptr) != PDH_STATUS(PDH_MORE_DATA))
        return;
      storage.resize(size);
      auto items =
          reinterpret_cast<PDH_FMT_COUNTERVALUE_ITEM_W *>(storage.data());
      if (PdhGetFormattedCounterArrayW(counter, format, &size, &count, items))
        return;
      for (DWORD i = 0; i < count; ++i)
        if (items[i].FmtValue.CStatus == PDH_CSTATUS_VALID_DATA ||
            items[i].FmtValue.CStatus == PDH_CSTATUS_NEW_DATA)
          f(items[i].szName, items[i].FmtValue.doubleValue);
    }
    double value(PDH_HCOUNTER counter) {
      PDH_FMT_COUNTERVALUE v{};
      return counter && !PdhGetFormattedCounterValue(
                            counter, PDH_FMT_DOUBLE | PDH_FMT_NOCAP100, nullptr,
                            &v)
                 ? v.doubleValue
                 : 0;
    }
  };
  struct Present {
    LONGLONG start;
    UINT interval;
    bool test;
  };

  static constexpr wchar_t sessionName[] = L"PrismRecorder";
  static constexpr size_t maximum = 512ull << 20;
  FILE *file = nullptr;
  HWND target{};
  DWORD pid = 0;
  double origin = 0;
  size_t written = 0;
  std::mutex mutex;
  std::condition_variable wake;
  std::string pending;
  bool quit = false;
  std::thread worker, consumer;
  std::vector<DWORD> compositors;
  TRACEHANDLE session = 0, trace = INVALID_PROCESSTRACE_HANDLE;
  std::unordered_map<DWORD, Present> presents;

  struct Properties {
    EVENT_TRACE_PROPERTIES p{};
    wchar_t name[32]{};
    Properties() {
      p.Wnode.BufferSize = sizeof(*this);
      p.Wnode.Flags = WNODE_FLAG_TRACED_GUID;
      p.Wnode.ClientContext = 1; // QPC timestamps
      p.LogFileMode = EVENT_TRACE_REAL_TIME_MODE;
      p.FlushTimer = 1;
      p.LoggerNameOffset = offsetof(Properties, name);
    }
  };

  static void WINAPI received(EVENT_RECORD *event) {
    static_cast<Recorder *>(event->UserContext)->present(*event);
  }
  void present(const EVENT_RECORD &event) {
    auto &header = event.EventHeader;
    auto id = header.EventDescriptor.Id;
    if (header.ProcessId != pid || (id != 42 && id != 43))
      return;
    if (id == 42) {
      // Present_Start: swapchain pointer, flags, sync interval.
      size_t offset = header.Flags & EVENT_HEADER_FLAG_32_BIT_HEADER ? 4 : 8;
      UINT fields[2]{};
      if (event.UserDataLength < offset + sizeof(fields))
        return;
      memcpy(fields, static_cast<BYTE *>(event.UserData) + offset,
             sizeof(fields));
      presents[header.ThreadId] = {header.TimeStamp.QuadPart, fields[1],
                                   (fields[0] & DXGI_PRESENT_TEST) != 0};
      return;
    }
    auto it = presents.find(header.ThreadId);
    if (it == presents.end())
      return;
    auto start = it->second;
    presents.erase(it);
    // Occlusion checks reuse Present with a test flag. They show no frame.
    if (!start.test)
      line(R"({"k":"p","t":%.3f,"b":%.3f,"v":%u})", time(start.start),
           milliseconds(header.TimeStamp.QuadPart - start.start),
           start.interval);
  }
  // Requires administrator rights or the Performance Log Users group.
  bool openTrace() {
    static constexpr GUID dxgi = {
        0xca11c036,
        0x0102,
        0x4a2d,
        {0xa6, 0xad, 0xf0, 0x3c, 0xfe, 0xd5, 0xd3, 0xc9}};
    stopTrace();
    Properties properties;
    if (StartTraceW(&session, sessionName, &properties.p)) {
      session = 0;
      return false;
    }
    struct {
      BOOLEAN include = TRUE;
      UCHAR reserved = 0;
      USHORT count = 2, ids[2] = {42, 43};
    } events;
    EVENT_FILTER_DESCRIPTOR filters[] = {
        {ULONGLONG(&pid), sizeof(pid), EVENT_FILTER_TYPE_PID},
        {ULONGLONG(&events), sizeof(events), EVENT_FILTER_TYPE_EVENT_ID}};
    ENABLE_TRACE_PARAMETERS parameters{ENABLE_TRACE_PARAMETERS_VERSION_2};
    parameters.EnableFilterDesc = filters;
    parameters.FilterDescCount = ARRAYSIZE(filters);
    EVENT_TRACE_LOGFILEW log{};
    log.LoggerName = const_cast<wchar_t *>(sessionName);
    log.ProcessTraceMode = PROCESS_TRACE_MODE_REAL_TIME |
                           PROCESS_TRACE_MODE_EVENT_RECORD |
                           PROCESS_TRACE_MODE_RAW_TIMESTAMP;
    log.EventRecordCallback = received;
    log.Context = this;
    if (EnableTraceEx2(session, &dxgi, EVENT_CONTROL_CODE_ENABLE_PROVIDER,
                       TRACE_LEVEL_INFORMATION, 0, 0, 0, &parameters) ||
        (trace = OpenTraceW(&log)) == INVALID_PROCESSTRACE_HANDLE) {
      stopTrace();
      session = 0;
      return false;
    }
    consumer =
        std::thread([this] { ProcessTrace(&trace, 1, nullptr, nullptr); });
    return true;
  }
  static std::vector<DWORD> findCompositors() {
    std::vector<DWORD> ids;
    HANDLE snapshot = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0);
    if (snapshot == INVALID_HANDLE_VALUE)
      return ids;
    PROCESSENTRY32W entry{sizeof(entry)};
    for (BOOL more = Process32FirstW(snapshot, &entry); more;
         more = Process32NextW(snapshot, &entry))
      if (!_wcsicmp(entry.szExeFile, L"dwm.exe"))
        ids.push_back(entry.th32ProcessID);
    CloseHandle(snapshot);
    return ids;
  }
  void sample(Counters &counters) {
    PdhCollectQueryData(counters.query);
    double game = 0, prism = 0, dwm = 0, other = 0, codec = 0, memory = 0;
    counters.each(counters.gpu, [&](const wchar_t *name, double v) {
      auto type = wcsstr(name, L"engtype_");
      if (!type || wcsncmp(name, L"pid_", 4))
        return;
      type += 8;
      auto id = wcstoul(name + 4, nullptr, 10);
      if (!_wcsnicmp(type, L"Video", 5))
        codec += v;
      if (_wcsicmp(type, L"3D"))
        return;
      bool compositor = std::find(compositors.begin(), compositors.end(), id) !=
                        compositors.end();
      (id == pid                     ? game
       : id == GetCurrentProcessId() ? prism
       : compositor                  ? dwm
                                     : other) += v;
    });
    counters.each(counters.memory,
                  [&](const wchar_t *, double v) { memory += v; });
    MEMORYSTATUSEX ram{sizeof(ram)};
    GlobalMemoryStatusEx(&ram);
    RECT client{};
    GetClientRect(target, &client);
    MONITORINFOEXW monitor{};
    monitor.cbSize = sizeof(monitor);
    DEVMODEW mode{};
    mode.dmSize = sizeof(mode);
    if (GetMonitorInfoW(MonitorFromWindow(target, MONITOR_DEFAULTTONEAREST),
                        &monitor))
      EnumDisplaySettingsW(monitor.szDevice, ENUM_CURRENT_SETTINGS, &mode);
    SYSTEM_POWER_STATUS power{};
    GetSystemPowerStatus(&power);
    line(
        R"({"k":"s","t":%.3f,"game":%.1f,"prism":%.1f,"dwm":%.1f,)"
        R"("other":%.1f,"codec":%.1f,"cpu":%.1f,"clock":%.1f,"vram":%.0f,"free":%.0f,)"
        R"("ac":%d,"fg":%d,"w":%ld,"h":%ld,"dw":%lu,"dh":%lu,"hz":%lu})",
        time(ticks()), game, prism, dwm, other, codec,
        counters.value(counters.load), counters.value(counters.clock),
        memory / (1 << 20), double(ram.ullAvailPhys >> 20),
        power.ACLineStatus == 1, GetForegroundWindow() == target, client.right,
        client.bottom, mode.dmPelsWidth, mode.dmPelsHeight,
        mode.dmDisplayFrequency);
  }
  void flush() {
    std::string batch;
    {
      std::lock_guard guard(mutex);
      batch.swap(pending);
    }
    fwrite(batch.data(), 1, batch.size(), file);
    fflush(file);
  }
  void work() {
    using namespace std::chrono_literals;
    SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_BELOW_NORMAL);
    Counters counters;
    std::unique_lock guard(mutex);
    while (!wake.wait_for(guard, 1s, [&] { return quit; })) {
      guard.unlock();
      if (!IsWindow(target))
        return flush();
      sample(counters);
      flush();
      guard.lock();
    }
  }

public:
  Recorder() = default;
  Recorder(const Recorder &) = delete;
  ~Recorder() { stop(); }

  static std::filesystem::path automaticPath() {
    wchar_t root[MAX_PATH]{}, name[64]{};
    if (!GetEnvironmentVariableW(L"LOCALAPPDATA", root, MAX_PATH))
      return {};
    SYSTEMTIME now;
    GetLocalTime(&now);
    swprintf_s(name, L"prism-%04u%02u%02u-%02u%02u%02u.jsonl", now.wYear,
               now.wMonth, now.wDay, now.wHour, now.wMinute, now.wSecond);
    return std::filesystem::path(root) / L"Prism" / L"logs" / name;
  }
  // Real-time ETW sessions outlive their process, so also call this on exit.
  static void stopTrace() {
    Properties properties;
    ControlTraceW(0, sessionName, &properties.p, EVENT_TRACE_CONTROL_STOP);
  }
  bool active() const { return file != nullptr; }
  double time(LONGLONG qpc) const { return milliseconds(qpc) - origin; }
  // Windows Graphics Capture reports QPC time in 100 ns units.
  double
  time(std::chrono::duration<int64_t, std::ratio<1, 10'000'000>> t) const {
    return double(t.count()) / 10'000. - origin;
  }
  bool start(HWND window, const std::filesystem::path &path) {
    stop();
    DWORD id = 0;
    GetWindowThreadProcessId(window, &id);
    std::error_code error;
    if (path.has_parent_path())
      std::filesystem::create_directories(path.parent_path(), error);
    if (!id || path.empty() || _wfopen_s(&file, path.c_str(), L"wb") || !file) {
      file = nullptr;
      return false;
    }
    target = window;
    pid = id;
    origin = milliseconds(ticks());
    written = 0;
    quit = false;
    pending.clear();
    presents.clear();
    compositors = findCompositors();
    bool traced = openTrace();
    line(R"({"k":"start","t":0,"schema":1,"presents":%s})",
         traced ? "true" : "false");
    if (!traced)
      puts("Game frame times unavailable. Add this account to Performance Log "
           "Users.");
    worker = std::thread([this] { work(); });
    return true;
  }
  void stop() {
    if (!file)
      return;
    if (session) {
      stopTrace();
      consumer.join();
      CloseTrace(trace);
      session = 0;
      trace = INVALID_PROCESSTRACE_HANDLE;
    }
    {
      std::lock_guard guard(mutex);
      quit = true;
    }
    wake.notify_one();
    worker.join();
    flush();
    fclose(file);
    file = nullptr;
  }
  void line(const char *format, ...) {
    char text[512];
    va_list args;
    va_start(args, format);
    int size = vsnprintf(text, sizeof(text), format, args);
    va_end(args);
    std::lock_guard guard(mutex);
    if (size <= 0 || size >= int(sizeof(text)) || written > maximum)
      return;
    pending.append(text, size).push_back('\n');
    written += size + 1;
  }
};
