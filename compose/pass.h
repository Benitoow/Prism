#pragma once
#include "upscale/IUpscaler.h"
#include <DirectXMath.h>
namespace compose {
struct Camera {
  DirectX::XMFLOAT4X4 inverseCurrent, previous;
  UINT w, h;
  float jitterX, jitterY;
};
enum class View : UINT { Upscaled, Color, Depth, Motion, Jitter };
// Input and output are distinct normalized working textures. Call on the
// immediate context.
bool run(up::IUpscaler &, up::Size, up::Frame, const Camera &, View, bool);
} // namespace compose
