#pragma once
#include <d3d11.h>
#include <memory>
namespace up {
enum class Preset { Quality, Balanced, Performance, UltraPerformance };
inline float ratio(Preset p) {
  constexpr float ratios[] = {1.5f, 1.7f, 2.f, 3.f};
  return ratios[unsigned(p) % 4];
}
struct Size {
  UINT w, h, outW, outH;
  bool valid() const {
    return w && h && outW >= w && outH >= h && outW <= 16384 && outH <= 16384;
  }
};
struct Frame {
  ID3D11DeviceContext *context;
  ID3D11Texture2D *color, *depth, *motion, *output;
  float jitterX = 0, jitterY = 0, ms = 16.67f, nearZ = .1f, farZ = 1000,
        fov = 1, sharpness = .2f;
  bool reset = false;
  bool valid(Size size, ID3D11Device *device) const;
};
struct IUpscaler {
  virtual ~IUpscaler() = default;
  virtual bool init(ID3D11Device *, Size) = 0;
  virtual bool resize(Size) = 0;
  virtual bool dispatch(const Frame &) = 0;
  virtual const char *provider() const = 0;
  // GPU time of the last dispatch, or 0 when the backend cannot measure it.
  virtual float gpuMs() const { return 0; }
};
std::unique_ptr<IUpscaler> makeFsr2();
std::unique_ptr<IUpscaler> makeSdk(const wchar_t *directory);
} // namespace up
