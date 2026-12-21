#pragma once
#include <windows.h>
#include <string>

// This short-lived window belongs to Prism. It never needs keyboard focus.
class Hint {
  HWND hwnd{};
  std::wstring title, details;
  static LRESULT CALLBACK proc(HWND h, UINT message, WPARAM wp, LPARAM lp) {
    if (message == WM_NCCREATE) {
      auto cs = reinterpret_cast<CREATESTRUCTW *>(lp);
      SetWindowLongPtrW(h, GWLP_USERDATA,
                        reinterpret_cast<LONG_PTR>(cs->lpCreateParams));
    }
    auto self = reinterpret_cast<Hint *>(GetWindowLongPtrW(h, GWLP_USERDATA));
    if (message == WM_PAINT && self) {
      PAINTSTRUCT ps;
      HDC dc = BeginPaint(h, &ps);
      RECT rect;
      GetClientRect(h, &rect);
      SetDCBrushColor(dc, RGB(12, 15, 21));
      auto brush = static_cast<HBRUSH>(GetStockObject(DC_BRUSH));
      FillRect(dc, &rect, brush);
      int unit = rect.bottom / 5;
      RECT rail{0, 0, unit / 4, rect.bottom};
      SetDCBrushColor(dc, RGB(138, 187, 255));
      FillRect(dc, &rail, brush);
      SetBkMode(dc, TRANSPARENT);
      auto line = [&](const std::wstring &s, int top, int height,
                      COLORREF color, int weight) {
        auto font = CreateFontW(-height, 0, 0, 0, weight, FALSE, FALSE, FALSE,
                                DEFAULT_CHARSET, OUT_DEFAULT_PRECIS,
                                CLIP_DEFAULT_PRECIS, ANTIALIASED_QUALITY,
                                DEFAULT_PITCH, L"Segoe UI");
        auto old = SelectObject(dc, font);
        SetTextColor(dc, color);
        RECT text{unit, top, rect.right - unit / 2, top + 2 * unit};
        DrawTextW(dc, s.c_str(), -1, &text,
                  DT_LEFT | DT_VCENTER | DT_SINGLELINE | DT_END_ELLIPSIS |
                      DT_NOPREFIX);
        SelectObject(dc, old);
        DeleteObject(font);
      };
      line(self->title, unit / 2, unit + 2, RGB(246, 248, 252), 600);
      line(self->details, unit * 5 / 2, unit - 1, RGB(173, 198, 231), 400);
      EndPaint(h, &ps);
      return 0;
    }
    if (message == WM_TIMER) {
      KillTimer(h, wp);
      ShowWindow(h, SW_HIDE);
      return 0;
    }
    return DefWindowProcW(h, message, wp, lp);
  }

public:
  ~Hint() {
    if (hwnd)
      DestroyWindow(hwnd);
  }
  void show(HWND owner, RECT monitor, const char *version, bool fallback,
            unsigned percent, up::Size size) {
    std::wstring title = L"Prism    /    ";
    if (version) {
      title += L"AMD ";
      for (; *version; ++version)
        title += wchar_t(*version);
    } else
      title += fallback ? L"Spatial fallback" : L"Spatial";
    title += L"    /    " + std::to_wstring(percent) + L" %";
    auto dims = [](UINT w, UINT h) {
      return std::to_wstring(w) + L" × " + std::to_wstring(h);
    };
    std::wstring details = dims(size.w, size.h);
    if (size.w == size.outW && size.h == size.outH)
      details += L"    ·    Native size";
    else
      details += L"   →   " + dims(size.outW, size.outH);
    note(owner, owner, monitor, title, details);
  }
  // Without an owner the window stays above a topmost borderless game.
  void note(HWND owner, HWND dpiSource, RECT monitor, std::wstring heading,
            std::wstring text) {
    title = std::move(heading);
    details = std::move(text);
    if (!hwnd) {
      WNDCLASSW cls{};
      cls.hInstance = GetModuleHandleW(nullptr);
      cls.lpfnWndProc = proc;
      cls.lpszClassName = L"PrismHint";
      if (!RegisterClassW(&cls) && GetLastError() != ERROR_CLASS_ALREADY_EXISTS)
        return;
      auto unit = MulDiv(16, GetDpiForWindow(dpiSource), 96);
      hwnd =
          CreateWindowExW(WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW |
                              WS_EX_NOACTIVATE | (owner ? 0 : WS_EX_TOPMOST),
                          cls.lpszClassName, L"Prism", WS_POPUP,
                          monitor.left + unit, monitor.top + unit, unit * 21,
                          unit * 5, owner, nullptr, cls.hInstance, this);
      if (!hwnd)
        return;
      SetLayeredWindowAttributes(hwnd, 0, 244, LWA_ALPHA);
    }
    SetTimer(hwnd, 1, 1800, nullptr);
    InvalidateRect(hwnd, nullptr, FALSE);
    ShowWindow(hwnd, SW_SHOWNOACTIVATE);
    UpdateWindow(hwnd);
  }
};
