#pragma once
#include "pass.h"
#include <wrl/client.h>
#include <chrono>
namespace compose {
class Pipeline {
  using Texture = Microsoft::WRL::ComPtr<ID3D11Texture2D>;
  using Clock = std::chrono::steady_clock;
  Texture depth, motion, output;
  std::unique_ptr<up::IUpscaler> backend;
  up::Size size{};
  DirectX::XMFLOAT4X4 previous{};
  Clock::time_point last{};
  bool history = false;

public:
  bool prepare(ID3D11Device *, up::Size, const wchar_t *);
  bool draw(ID3D11DeviceContext *, ID3D11Resource *, ID3D11Resource *,
            ID3D11Resource *, const DirectX::XMFLOAT4X4 &, DirectX::XMFLOAT2,
            bool, View, float, float, float, float);
  void invalidate() { history = false; }
  bool ready() const { return bool(backend); }
  const char *provider() const { return backend ? backend->provider() : ""; }
};
} // namespace compose
