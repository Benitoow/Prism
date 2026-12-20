#include "check.h"
#include "jitter/temporal.h"
using namespace temporal;
bool nearEq(float a, float b) { return fabsf(a - b) < .0001f; }
int main() {
  CHECK(phases(1.0f) == 16 && phases(1.5f) == 18 && phases(2) == 32 &&
        phases(3) == 72);
  auto a = sample(0, 1.5f), b = sample(1, 1.5f);
  CHECK(a.x == 0 && nearEq(a.y, -1.f / 6) && b.x == -.25f &&
        nearEq(b.y, 1.f / 6));
  CHECK(sample(18, 1.5f).x == a.x && sample(18, 1.5f).y == a.y);
  struct {
    XMFLOAT4 pad{1, 2, 3, 4};
    XMFLOAT4X4 m;
  } cb;
  XMStoreFloat4x4(&cb.m, XMMatrixPerspectiveFovLH(1, 1, .1f, 100));
  CHECK(!inject(&cb, sizeof(cb) - 1, 16, b, 100, 200));
  CHECK(inject(&cb, sizeof(cb), 16, b, 100, 200));
  CHECK(nearEq(cb.m._31, -.005f) && nearEq(cb.m._32, -1.f / 600) &&
        cb.pad.w == 4);
  auto id = XMMatrixIdentity();
  auto v = motion({.2f, .6f}, .1f, id, id, 100, 200);
  CHECK(nearEq(v.x, 0) && nearEq(v.y, 0));
  v = motion({.5f, .5f}, .8f, id, XMMatrixTranslation(.2f, .1f, 0), 100, 200);
  CHECK(nearEq(v.x, 10) && nearEq(v.y, -10));
  auto p = XMMatrixPerspectiveFovLH(1, 1.6f, .1f, 500);
  v = motion({.3f, .6f}, .8f, XMMatrixInverse(nullptr, p), p, 100, 200);
  CHECK(nearEq(v.x, 0) && nearEq(v.y, 0));
}
