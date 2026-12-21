#pragma once
#include <windows.h>
#include <dwmapi.h>
#include <d3d11.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Graphics.Capture.h>
#include <winrt/Windows.Graphics.DirectX.Direct3D11.h>
#include <windows.graphics.capture.interop.h>
#include <windows.graphics.directx.direct3d11.interop.h>
#include "upscale/IUpscaler.h"
#include "timing.h"
#include "PREPARE.h"
#include "SPATIAL.h"
#include "RESOLVE.h"
#include <cstdio>
#include <chrono>
#include <string>
#include <array>
#include <cmath>
#include <filesystem>
#include <algorithm>
namespace cap = winrt::Windows::Graphics::Capture;
namespace dx = winrt::Windows::Graphics::DirectX;
using winrt::check_hresult;
using winrt::com_ptr;
using Tex = com_ptr<ID3D11Texture2D>;
struct Surface {
  Tex t;
  com_ptr<ID3D11ShaderResourceView> srv;
  com_ptr<ID3D11UnorderedAccessView> uav;
};
struct Filter {
  com_ptr<ID3D11Device> d;
  com_ptr<ID3D11DeviceContext> c;
  com_ptr<ID3D11Buffer> params;
  com_ptr<ID3D11SamplerState> sampler;
  com_ptr<ID3D11ComputeShader> prep, resolve, spatial;
  Surface history, color, depth, motion, output, screen;
  std::unique_ptr<up::IUpscaler> sdk;
  up::Size size{};
  UINT width, height;
  using Clock = std::chrono::steady_clock;
  Clock::time_point last{};
  double sdkMs = 0; // CPU time blocked in the last SDK dispatch
  struct Params {
    UINT w, h, a, b, x, y, padX, padY, W, H;
    float strength;
    UINT reset;
  } data{};
  static_assert(sizeof(Params) == 48);
  void adjust(float value, bool reset) {
    if (data.strength != value || data.reset != UINT(reset)) {
      data.strength = value;
      data.reset = reset;
      c->UpdateSubresource(params.get(), 0, nullptr, &data, 0, 0);
    }
  }
  Surface make(UINT w, UINT h, DXGI_FORMAT fmt) {
    Surface s;
    D3D11_TEXTURE2D_DESC desc{w,
                              h,
                              1,
                              1,
                              fmt,
                              {1, 0},
                              D3D11_USAGE_DEFAULT,
                              D3D11_BIND_SHADER_RESOURCE |
                                  D3D11_BIND_UNORDERED_ACCESS};
    check_hresult(d->CreateTexture2D(&desc, nullptr, s.t.put()));
    check_hresult(d->CreateShaderResourceView(s.t.get(), nullptr, s.srv.put()));
    check_hresult(
        d->CreateUnorderedAccessView(s.t.get(), nullptr, s.uav.put()));
    return s;
  }
  void init(UINT w, UINT h, UINT x, UINT y, UINT W, UINT H, float strength,
            bool useSdk, const wchar_t *dir) {
    width = W;
    height = H;
    float scale = std::min(float(W) / w, float(H) / h);
    UINT a = std::min(W, UINT(w * scale + .5f)),
         b = std::min(H, UINT(h * scale + .5f));
    size = {w, h, a, b};
    if (!a || !b)
      throw winrt::hresult_invalid_argument();
    data = {w, h, a, b, x, y, (W - a) / 2, (H - b) / 2, W, H, strength, 1};
    printf("%ux%u -> %ux%u\n", w, h, a, b);
    D3D11_BUFFER_DESC cb{sizeof(data), D3D11_USAGE_DEFAULT,
                         D3D11_BIND_CONSTANT_BUFFER};
    D3D11_SUBRESOURCE_DATA sub{&data};
    check_hresult(d->CreateBuffer(&cb, &sub, params.put()));
    D3D11_SAMPLER_DESC sd{};
    sd.Filter = D3D11_FILTER_MIN_MAG_MIP_LINEAR;
    sd.AddressU = sd.AddressV = sd.AddressW = D3D11_TEXTURE_ADDRESS_CLAMP;
    sd.ComparisonFunc = D3D11_COMPARISON_NEVER;
    check_hresult(d->CreateSamplerState(&sd, sampler.put()));
    check_hresult(d->CreateComputeShader(SPATIAL_cs, sizeof(SPATIAL_cs),
                                         nullptr, spatial.put()));
    screen = make(W, H, DXGI_FORMAT_R8G8B8A8_UNORM);
    if (!useSdk)
      return;
    if (!size.valid() ||
        GetFileAttributesW(
            (std::filesystem::path(dir) / L"amd_fidelityfx_loader_dx12.dll")
                .c_str()) == INVALID_FILE_ATTRIBUTES) {
      puts("Unsupported size or AMD directory. Using spatial scaling.");
      return;
    }
    sdk = up::makeSdk(dir);
    if (!sdk->init(d.get(), size)) {
      puts("SDK unavailable. Using spatial scaling.");
      sdk.reset();
      return;
    }
    printf("AMD SDK %s\n", sdk->provider());
    check_hresult(d->CreateComputeShader(PREPARE_cs, sizeof(PREPARE_cs),
                                         nullptr, prep.put()));
    check_hresult(d->CreateComputeShader(RESOLVE_cs, sizeof(RESOLVE_cs),
                                         nullptr, resolve.put()));
    history = make(w, h, DXGI_FORMAT_R16G16B16A16_FLOAT);
    color = make(w, h, DXGI_FORMAT_R16G16B16A16_FLOAT);
    depth = make(w, h, DXGI_FORMAT_R32_FLOAT);
    motion = make(w, h, DXGI_FORMAT_R16G16_FLOAT);
    output = make(a, b, DXGI_FORMAT_R16G16B16A16_FLOAT);
    float z[] = {.5f, .5f, .5f, 1};
    c->ClearUnorderedAccessViewFloat(depth.uav.get(), z);
    c->ClearUnorderedAccessViewFloat(history.uav.get(), z);
  }
  void pass(ID3D11ComputeShader *shader, ID3D11ShaderResourceView *src,
            bool prepare = false) {
    ID3D11ShaderResourceView *views[] = {src,
                                         prepare ? history.srv.get() : nullptr};
    ID3D11UnorderedAccessView *targets[] = {
        prepare ? color.uav.get() : screen.uav.get(),
        prepare ? motion.uav.get() : nullptr};
    auto cb = params.get();
    auto sm = sampler.get();
    c->CSSetShader(shader, nullptr, 0);
    c->CSSetConstantBuffers(0, 1, &cb);
    c->CSSetSamplers(0, 1, &sm);
    c->CSSetShaderResources(0, 2, views);
    c->CSSetUnorderedAccessViews(0, 2, targets, nullptr);
    c->Dispatch(((prepare ? size.w : width) + 7) / 8,
                ((prepare ? size.h : height) + 7) / 8, 1);
    c->ClearState();
  }
  void draw(ID3D11Texture2D *input, float strength, GpuTimer *timer = nullptr) {
    auto mark = [&](GpuTimer::Mark m) {
      if (timer)
        timer->mark(m);
    };
    sdkMs = 0;
    com_ptr<ID3D11ShaderResourceView> source;
    check_hresult(d->CreateShaderResourceView(input, nullptr, source.put()));
    if (sdk) {
      auto now = Clock::now();
      float elapsed =
          std::chrono::duration<float, std::milli>(now - last).count();
      up::Frame f{c.get(), color.t.get(), depth.t.get(), motion.t.get(),
                  output.t.get()};
      f.ms = std::clamp(float(elapsed), 1.f, 100.f);
      f.reset = last == Clock::time_point{} || elapsed > 100;
      f.sharpness = strength;
      if (f.reset)
        f.ms = 16.67f;
      adjust(strength, f.reset);
      pass(prep.get(), source.get(), true);
      mark(GpuTimer::Prepared);
      last = now;
      auto before = ticks();
      bool upscaled = sdk->dispatch(f);
      sdkMs = milliseconds(ticks() - before);
      mark(GpuTimer::Upscaled);
      if (upscaled) {
        pass(resolve.get(), output.srv.get());
        std::swap(history, color);
        return;
      }
      puts("Dispatch failed. Using spatial scaling.");
      sdk.reset();
    } else {
      mark(GpuTimer::Prepared);
      mark(GpuTimer::Upscaled);
    }
    adjust(strength, false);
    pass(spatial.get(), source.get());
  }
};
