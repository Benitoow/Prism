#pragma once
#include <windows.h>
#include <d3d11.h>
#include <winrt/base.h>
#include <array>

inline LONGLONG ticks() {
  LARGE_INTEGER value;
  QueryPerformanceCounter(&value);
  return value.QuadPart;
}
inline double milliseconds(LONGLONG span) {
  static const double scale = [] {
    LARGE_INTEGER frequency;
    QueryPerformanceFrequency(&frequency);
    return 1000. / double(frequency.QuadPart);
  }();
  return double(span) * scale;
}

// Results arrive a few frames late. Reading them never stalls the pipeline.
class GpuTimer {
public:
  // Prepare, SDK, Scale and Copy are the spans between consecutive marks.
  enum Mark { Begin, Prepared, Upscaled, Scaled, Copied, Count };
  struct Result {
    unsigned id = 0;
    bool valid = false;
    std::array<double, Count - 1> ms{};
  };

private:
  struct Slot {
    winrt::com_ptr<ID3D11Query> disjoint;
    std::array<winrt::com_ptr<ID3D11Query>, Count> marks;
    unsigned id = 0;
    bool pending = false;
  };
  winrt::com_ptr<ID3D11DeviceContext> context;
  std::array<Slot, 8> slots;
  size_t write = 0, read = 0;
  Slot *open = nullptr;

public:
  void begin(ID3D11Device *d, ID3D11DeviceContext *c, unsigned id) {
    if (!context) {
      for (auto &slot : slots) {
        D3D11_QUERY_DESC desc{D3D11_QUERY_TIMESTAMP_DISJOINT};
        winrt::check_hresult(d->CreateQuery(&desc, slot.disjoint.put()));
        desc.Query = D3D11_QUERY_TIMESTAMP;
        for (auto &mark : slot.marks)
          winrt::check_hresult(d->CreateQuery(&desc, mark.put()));
      }
      context.copy_from(c);
    }
    auto &slot = slots[write % slots.size()];
    // Skip a sample instead of waiting when the GPU is eight frames behind.
    if (slot.pending)
      return;
    open = &slot;
    slot.id = id;
    context->Begin(slot.disjoint.get());
    mark(Begin);
  }
  void mark(Mark m) {
    if (open)
      context->End(open->marks[m].get());
  }
  void end() {
    if (!open)
      return;
    mark(Copied);
    context->End(open->disjoint.get());
    open->pending = true;
    open = nullptr;
    ++write;
  }
  bool next(Result &result) {
    auto &slot = slots[read % slots.size()];
    D3D11_QUERY_DATA_TIMESTAMP_DISJOINT clock{};
    std::array<UINT64, Count> t{};
    if (!slot.pending ||
        context->GetData(slot.disjoint.get(), &clock, sizeof(clock),
                         D3D11_ASYNC_GETDATA_DONOTFLUSH))
      return false;
    for (size_t i = 0; i < t.size(); ++i)
      if (context->GetData(slot.marks[i].get(), &t[i], sizeof(t[i]),
                           D3D11_ASYNC_GETDATA_DONOTFLUSH))
        return false;
    result.id = slot.id;
    result.valid = !clock.Disjoint && clock.Frequency;
    for (size_t i = 0; result.valid && i < result.ms.size(); ++i)
      result.ms[i] = double(t[i + 1] - t[i]) * 1000. / double(clock.Frequency);
    slot.pending = false;
    ++read;
    return true;
  }
};
