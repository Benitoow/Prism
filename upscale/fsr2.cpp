#include "IUpscaler.h"
#include "ffx_fsr2.h"
#include "dx11/ffx_fsr2_dx11.h"
#include <cmath>
#include <vector>
#include <wrl/client.h>
namespace up {
using Microsoft::WRL::ComPtr;
bool Frame::valid(Size s, ID3D11Device *device) const {
  if (!context || !device ||
      context->GetType() != D3D11_DEVICE_CONTEXT_IMMEDIATE || !s.valid())
    return false;
  ComPtr<ID3D11Device> owner;
  context->GetDevice(&owner);
  if (owner.Get() != device)
    return false;
  auto check = [&](ID3D11Texture2D *t, UINT w, UINT h, DXGI_FORMAT format,
                   UINT flags) {
    if (!t)
      return false;
    D3D11_TEXTURE2D_DESC desc;
    t->GetDesc(&desc);
    t->GetDevice(owner.ReleaseAndGetAddressOf());
    return owner.Get() == device && desc.Width == w && desc.Height == h &&
           desc.Format == format && desc.ArraySize == 1 &&
           desc.MipLevels == 1 && desc.SampleDesc.Count == 1 &&
           (desc.BindFlags & flags) == flags;
  };
  return color != output &&
         check(color, s.w, s.h, DXGI_FORMAT_R16G16B16A16_FLOAT,
               D3D11_BIND_SHADER_RESOURCE) &&
         check(depth, s.w, s.h, DXGI_FORMAT_R32_FLOAT,
               D3D11_BIND_SHADER_RESOURCE) &&
         check(motion, s.w, s.h, DXGI_FORMAT_R16G16_FLOAT,
               D3D11_BIND_SHADER_RESOURCE) &&
         check(output, s.outW, s.outH, DXGI_FORMAT_R16G16B16A16_FLOAT,
               D3D11_BIND_UNORDERED_ACCESS) &&
         ms > 0 && std::isfinite(ms) && nearZ > 0 && farZ > nearZ &&
         std::isfinite(farZ) && fov > 0 && fov < 3.142f && sharpness >= 0 &&
         sharpness <= 1 && std::isfinite(jitterX) && std::isfinite(jitterY);
}
class Fsr2Dx11Backend final : public IUpscaler {
  ComPtr<ID3D11Device> device;
  FfxFsr2Context ctx{};
  Size size{};
  std::vector<unsigned char> scratch;
  bool ready = false, first = true;
  void clear() {
    if (ready)
      ffxFsr2ContextDestroy(&ctx);
    ready = false;
    first = true;
  }

public:
  ~Fsr2Dx11Backend() { clear(); }
  const char *provider() const override { return ready ? "FSR 2.2 DX11" : ""; }
  bool init(ID3D11Device *d, Size s) override {
    clear();
    device = d;
    return resize(s);
  }
  bool resize(Size s) override {
    clear();
    if (!device || !s.valid())
      return false;
    size = s;
    FfxFsr2ContextDescription desc{};
    desc.device = ffxGetDeviceDX11(device.Get());
    desc.maxRenderSize = {s.w, s.h};
    desc.displaySize = {s.outW, s.outH};
    desc.flags = FFX_FSR2_ENABLE_AUTO_EXPOSURE;
    try {
      scratch.assign(ffxFsr2GetScratchMemorySizeDX11(), 0);
    } catch (...) {
      return false;
    }
    if (ffxFsr2GetInterfaceDX11(&desc.callbacks, device.Get(), scratch.data(),
                                scratch.size()) != FFX_OK)
      return false;
    ready = ffxFsr2ContextCreate(&ctx, &desc) == FFX_OK;
    return ready;
  }
  bool dispatch(const Frame &f) override {
    if (!ready || !f.valid(size, device.Get()))
      return false;
    FfxFsr2DispatchDescription p{};
    p.commandList = f.context;
    p.color = ffxGetResourceDX11(&ctx, f.color, L"Color");
    p.depth = ffxGetResourceDX11(&ctx, f.depth, L"Depth");
    p.motionVectors = ffxGetResourceDX11(&ctx, f.motion, L"Motion");
    p.output = ffxGetResourceDX11(&ctx, f.output, L"Output",
                                  FFX_RESOURCE_STATE_UNORDERED_ACCESS);
    p.jitterOffset = {f.jitterX, f.jitterY};
    p.motionVectorScale = {1, 1};
    p.renderSize = {size.w, size.h};
    p.enableSharpening = f.sharpness > 0;
    p.sharpness = f.sharpness;
    p.frameTimeDelta = f.ms;
    p.preExposure = 1;
    p.reset = first || f.reset;
    p.cameraNear = f.nearZ;
    p.cameraFar = f.farZ;
    p.cameraFovAngleVertical = f.fov;
    p.viewSpaceToMetersFactor = 1;
    first = ffxFsr2ContextDispatch(&ctx, &p) != FFX_OK;
    return !first;
  }
};
std::unique_ptr<IUpscaler> makeFsr2() {
  return std::make_unique<Fsr2Dx11Backend>();
}
} // namespace up
