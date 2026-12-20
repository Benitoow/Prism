#pragma once
#include <atomic>
#include <d3d11.h>
struct Controls {
  std::atomic<bool> enabled{false};
  std::atomic<unsigned> preset{0}, view{0};
  int keys[3]{VK_F9, VK_F10, VK_F8};
  float sharpness = .2f;
  bool observe = false, sdk = false, jitter = false;
  wchar_t amd[MAX_PATH]{};
  void poll();
};
extern Controls controls;
void logLine(const char *);
void observe(ID3D11Device **, ID3D11DeviceContext **, IDXGISwapChain **);
