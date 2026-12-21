#include "IUpscaler.h"
#include <d3d11_4.h>
#include <wrl/client.h>
#include <string>
#include <array>
#include "api/include/ffx_api_loader.h"
#include "api/include/dx12/ffx_api_dx12.h"
#include "upscalers/include/ffx_upscale.h"
namespace up {
using Microsoft::WRL::ComPtr;
namespace {
struct NtHandle {
  HANDLE h = nullptr;
  ~NtHandle() {
    if (h)
      CloseHandle(h);
  }
};
struct Shared {
  ComPtr<ID3D11Texture2D> t;
  ComPtr<ID3D12Resource> r;
  bool create(ID3D11Device *d, ID3D12Device *gpu, UINT w, UINT h,
              DXGI_FORMAT fmt) {
    D3D11_TEXTURE2D_DESC desc{
        w,
        h,
        1,
        1,
        fmt,
        {1, 0},
        D3D11_USAGE_DEFAULT,
        D3D11_BIND_SHADER_RESOURCE | D3D11_BIND_UNORDERED_ACCESS,
        0,
        D3D11_RESOURCE_MISC_SHARED_NTHANDLE | D3D11_RESOURCE_MISC_SHARED};
    ComPtr<IDXGIResource1> dx;
    NtHandle handle;
    return SUCCEEDED(d->CreateTexture2D(&desc, nullptr, &t)) &&
           SUCCEEDED(t.As(&dx)) &&
           SUCCEEDED(dx->CreateSharedHandle(
               nullptr, DXGI_SHARED_RESOURCE_READ | DXGI_SHARED_RESOURCE_WRITE,
               nullptr, &handle.h)) &&
           SUCCEEDED(gpu->OpenSharedHandle(handle.h, IID_PPV_ARGS(&r)));
  }
};
struct Session {
  HMODULE loader = nullptr;
  ffxFunctions fn{};
  ffxContext ctx = nullptr;
  ComPtr<ID3D12Device> gpu;
  ComPtr<ID3D12CommandQueue> queue;
  ComPtr<ID3D12CommandAllocator> allocator;
  ComPtr<ID3D12GraphicsCommandList> list;
  ComPtr<ID3D12Fence> fence;
  ComPtr<ID3D11Fence> sync;
  std::array<Shared, 4> shared;
  Size size{};
  UINT64 tick = 0;
  bool first = true;
  std::string version;
  ComPtr<ID3D12QueryHeap> timestamps;
  ComPtr<ID3D12Resource> readback;
  UINT64 frequency = 0;
  float gpuMs = 0;
  ~Session() {
    if (ctx && fn.DestroyContext)
      fn.DestroyContext(&ctx, nullptr);
    if (loader)
      FreeLibrary(loader);
  }
  bool init(ID3D11Device *d, Size s, const std::wstring &dir) {
    size = s;
    ComPtr<ID3D11Device5> d5;
    ComPtr<IDXGIDevice> dx;
    ComPtr<IDXGIAdapter> a;
    if (FAILED(d->QueryInterface(IID_PPV_ARGS(&d5))) || FAILED(d5.As(&dx)) ||
        FAILED(dx->GetAdapter(&a)) ||
        FAILED(D3D12CreateDevice(a.Get(), D3D_FEATURE_LEVEL_11_0,
                                 IID_PPV_ARGS(&gpu))))
      return false;
    D3D12_COMMAND_QUEUE_DESC q{};
    NtHandle h;
    if (FAILED(gpu->CreateCommandQueue(&q, IID_PPV_ARGS(&queue))) ||
        FAILED(gpu->CreateCommandAllocator(q.Type, IID_PPV_ARGS(&allocator))) ||
        FAILED(gpu->CreateCommandList(0, q.Type, allocator.Get(), nullptr,
                                      IID_PPV_ARGS(&list))) ||
        FAILED(list->Close()) ||
        FAILED(gpu->CreateFence(0, D3D12_FENCE_FLAG_SHARED,
                                IID_PPV_ARGS(&fence))) ||
        FAILED(gpu->CreateSharedHandle(fence.Get(), nullptr, GENERIC_ALL,
                                       nullptr, &h.h)) ||
        FAILED(d5->OpenSharedFence(h.h, IID_PPV_ARGS(&sync))))
      return false;
    if (!shared[0].create(d, gpu.Get(), s.w, s.h,
                          DXGI_FORMAT_R16G16B16A16_FLOAT) ||
        !shared[1].create(d, gpu.Get(), s.w, s.h, DXGI_FORMAT_R32_FLOAT) ||
        !shared[2].create(d, gpu.Get(), s.w, s.h, DXGI_FORMAT_R16G16_FLOAT) ||
        !shared[3].create(d, gpu.Get(), s.outW, s.outH,
                          DXGI_FORMAT_R16G16B16A16_FLOAT))
      return false;
    if (dir.empty() ||
        GetFileAttributesW(
            (dir + L"\\amd_fidelityfx_upscaler_dx12.dll").c_str()) ==
            INVALID_FILE_ATTRIBUTES)
      return false;
    loader = LoadLibraryExW(
        (dir + L"\\amd_fidelityfx_loader_dx12.dll").c_str(), nullptr,
        LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!loader)
      return false;
    ffxLoadFunctions(&fn, loader);
    if (!fn.CreateContext || !fn.DestroyContext || !fn.Query || !fn.Dispatch ||
        !fn.Configure)
      return false;
    ffxCreateContextDescUpscaleVersion api{
        {FFX_API_CREATE_CONTEXT_DESC_TYPE_UPSCALE_VERSION},
        FFX_UPSCALER_VERSION};
    ffxCreateBackendDX12Desc backend{
        {FFX_API_CREATE_CONTEXT_DESC_TYPE_BACKEND_DX12, &api.header},
        gpu.Get()};
    ffxCreateContextDescUpscale create{
        {FFX_API_CREATE_CONTEXT_DESC_TYPE_UPSCALE, &backend.header},
        FFX_UPSCALE_ENABLE_AUTO_EXPOSURE,
        {s.w, s.h},
        {s.outW, s.outH}};
    if (fn.CreateContext(&ctx, &create.header, nullptr) != FFX_API_RETURN_OK)
      return false;
    ffxQueryGetProviderVersion query{
        {FFX_API_QUERY_DESC_TYPE_GET_PROVIDER_VERSION}};
    version = fn.Query(&ctx, &query.header) == 0 && query.versionName
                  ? query.versionName
                  : "Unknown SDK provider";
    initTimer();
    return true;
  }
  // Optional. Dispatch still works when timestamps are unavailable.
  void initTimer() {
    D3D12_QUERY_HEAP_DESC desc{D3D12_QUERY_HEAP_TYPE_TIMESTAMP, 2};
    D3D12_HEAP_PROPERTIES heap{D3D12_HEAP_TYPE_READBACK};
    D3D12_RESOURCE_DESC buffer{D3D12_RESOURCE_DIMENSION_BUFFER,
                               0,
                               2 * sizeof(UINT64),
                               1,
                               1,
                               1,
                               DXGI_FORMAT_UNKNOWN,
                               {1, 0},
                               D3D12_TEXTURE_LAYOUT_ROW_MAJOR};
    if (FAILED(queue->GetTimestampFrequency(&frequency)) || !frequency ||
        FAILED(gpu->CreateQueryHeap(&desc, IID_PPV_ARGS(&timestamps))) ||
        FAILED(gpu->CreateCommittedResource(
            &heap, D3D12_HEAP_FLAG_NONE, &buffer,
            D3D12_RESOURCE_STATE_COPY_DEST, nullptr, IID_PPV_ARGS(&readback))))
      readback.Reset();
  }
  void readTimer() {
    D3D12_RANGE range{0, 2 * sizeof(UINT64)}, none{};
    UINT64 *t = nullptr;
    gpuMs = 0;
    if (!readback ||
        FAILED(readback->Map(0, &range, reinterpret_cast<void **>(&t))))
      return;
    if (t[1] > t[0])
      gpuMs = float(double(t[1] - t[0]) * 1000. / double(frequency));
    readback->Unmap(0, &none);
  }
  void barriers(bool release) {
    D3D12_RESOURCE_BARRIER b[4]{};
    for (int i = 0; i < 4; i++) {
      auto state = i == 3 ? D3D12_RESOURCE_STATE_UNORDERED_ACCESS
                          : D3D12_RESOURCE_STATE_NON_PIXEL_SHADER_RESOURCE;
      b[i].Transition = {shared[i].r.Get(),
                         D3D12_RESOURCE_BARRIER_ALL_SUBRESOURCES,
                         release ? state : D3D12_RESOURCE_STATE_COMMON,
                         release ? D3D12_RESOURCE_STATE_COMMON : state};
    }
    list->ResourceBarrier(4, b);
  }
  bool dispatch(const Frame &f) {
    ComPtr<ID3D11DeviceContext4> c;
    if (FAILED(f.context->QueryInterface(IID_PPV_ARGS(&c))) ||
        FAILED(allocator->Reset()) ||
        FAILED(list->Reset(allocator.Get(), nullptr)))
      return false;
    barriers(false);
    ffxDispatchDescUpscale p{{FFX_API_DISPATCH_DESC_TYPE_UPSCALE}};
    p.commandList = list.Get();
    p.color = ffxApiGetResourceDX12(shared[0].r.Get());
    p.depth = ffxApiGetResourceDX12(shared[1].r.Get());
    p.motionVectors = ffxApiGetResourceDX12(shared[2].r.Get());
    p.output = ffxApiGetResourceDX12(shared[3].r.Get(),
                                     FFX_API_RESOURCE_STATE_UNORDERED_ACCESS,
                                     FFX_API_RESOURCE_USAGE_UAV);
    p.jitterOffset = {f.jitterX, f.jitterY};
    p.motionVectorScale = {1, 1};
    p.renderSize = {size.w, size.h};
    p.upscaleSize = {size.outW, size.outH};
    p.enableSharpening = f.sharpness > 0;
    p.sharpness = f.sharpness;
    p.frameTimeDelta = f.ms;
    p.preExposure = 1;
    p.reset = first || f.reset;
    p.cameraNear = f.nearZ;
    p.cameraFar = f.farZ;
    p.cameraFovAngleVertical = f.fov;
    p.viewSpaceToMetersFactor = 1;
    if (readback)
      list->EndQuery(timestamps.Get(), D3D12_QUERY_TYPE_TIMESTAMP, 0);
    if (fn.Dispatch(&ctx, &p.header) != 0)
      return false;
    if (readback) {
      list->EndQuery(timestamps.Get(), D3D12_QUERY_TYPE_TIMESTAMP, 1);
      list->ResolveQueryData(timestamps.Get(), D3D12_QUERY_TYPE_TIMESTAMP, 0, 2,
                             readback.Get(), 0);
    }
    barriers(true);
    if (FAILED(list->Close()))
      return false;
    c->CopyResource(shared[0].t.Get(), f.color);
    c->CopyResource(shared[1].t.Get(), f.depth);
    c->CopyResource(shared[2].t.Get(), f.motion);
    if (FAILED(c->Signal(sync.Get(), ++tick)))
      return false;
    c->Flush();
    if (FAILED(queue->Wait(fence.Get(), tick)))
      return false;
    ID3D12CommandList *cmds[] = {list.Get()};
    queue->ExecuteCommandLists(1, cmds);
    // One in-flight frame. CPU completion protects allocator reuse and context
    // teardown.
    if (FAILED(queue->Signal(fence.Get(), ++tick)) ||
        FAILED(fence->SetEventOnCompletion(tick, nullptr)) ||
        fence->GetCompletedValue() != tick || FAILED(c->Wait(sync.Get(), tick)))
      return false;
    c->CopyResource(f.output, shared[3].t.Get());
    readTimer();
    first = false;
    return true;
  }
};
} // namespace
class FfxSdkDx12Backend final : public IUpscaler {
  std::wstring dir;
  ComPtr<ID3D11Device> device;
  std::unique_ptr<Session> session;

public:
  explicit FfxSdkDx12Backend(const wchar_t *path) : dir(path ? path : L"") {}
  bool init(ID3D11Device *d, Size s) override {
    device = d;
    return resize(s);
  }
  bool resize(Size s) override {
    session.reset();
    if (!device || !s.valid())
      return false;
    try {
      auto next = std::make_unique<Session>();
      if (!next->init(device.Get(), s, dir))
        return false;
      session = std::move(next);
      return true;
    } catch (...) {
      return false;
    }
  }
  bool dispatch(const Frame &f) override {
    if (!session || !f.valid(session->size, device.Get()))
      return false;
    if (session->dispatch(f))
      return true;
    session.reset();
    return false;
  }
  const char *provider() const override {
    return session ? session->version.c_str() : "";
  }
  float gpuMs() const override { return session ? session->gpuMs : 0; }
};
std::unique_ptr<IUpscaler> makeSdk(const wchar_t *dir) {
  return std::make_unique<FfxSdkDx12Backend>(dir);
}
} // namespace up
