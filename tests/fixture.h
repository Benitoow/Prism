#pragma once
#include <dxgi.h>
// Private test layout. Never compiled into the proxy.
namespace gta {
constexpr unsigned renderW = 128, renderH = 72;
constexpr auto color = DXGI_FORMAT_R16G16B16A16_FLOAT,
               depth = DXGI_FORMAT_D32_FLOAT;
constexpr unsigned vsSlot = 1, bytes = 128, offset = 64, viewOffset = 0,
                   srvSlot = 2, vertices = 3;
constexpr float nearZ = .1f, farZ = 1000, fov = 1;
constexpr bool validated = true;
} // namespace gta
