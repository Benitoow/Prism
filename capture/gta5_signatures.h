#pragma once
#include <dxgi.h>
namespace gta {
// clang-format off
// VERIFY IN RENDERDOC — internal dimensions, ratio and resize
constexpr unsigned renderW = 0, renderH = 0;
// VERIFY IN RENDERDOC — pre-HUD color view and color space
constexpr auto color = DXGI_FORMAT_UNKNOWN;
// VERIFY IN RENDERDOC — DSV, compatible SRV, MSAA and reversed Z
constexpr auto depth = DXGI_FORMAT_UNKNOWN;
// VERIFY IN RENDERDOC — VS slot, size, layout, projection and view offsets
constexpr unsigned vsSlot = ~0u, bytes = 0, offset = 0, viewOffset = 0;
// VERIFY IN RENDERDOC — clip planes, vertical FOV in radians and world units
constexpr float nearZ = 0, farZ = 0, fov = 0;
// VERIFY IN RENDERDOC — PS input, shader, Draw or DrawIndexed and native target
constexpr unsigned srvSlot = ~0u, vertices = 0;
// VERIFY IN RENDERDOC — object motion for cars and pedestrians or reactive mask
// VERIFY IN RENDERDOC — order, uniqueness and history across frames before enabling
constexpr bool validated = false;
// clang-format on
} // namespace gta
