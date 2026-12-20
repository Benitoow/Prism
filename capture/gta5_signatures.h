#pragma once
#include <dxgi.h>
namespace gta {
// clang-format off
// À VALIDER RENDERDOC — dimensions internes, ratio et changements de résolution
constexpr unsigned renderW = 0, renderH = 0;
// À VALIDER RENDERDOC — vue couleur avant HUD et espace colorimétrique
constexpr auto color = DXGI_FORMAT_UNKNOWN;
// À VALIDER RENDERDOC — DSV, SRV compatible, MSAA et Z inversé
constexpr auto depth = DXGI_FORMAT_UNKNOWN;
// À VALIDER RENDERDOC — slot VS, taille, orientation et offsets de projection et de vue
constexpr unsigned vsSlot = ~0u, bytes = 0, offset = 0, viewOffset = 0;
// À VALIDER RENDERDOC — plans de coupe, FOV vertical en radians et unité du monde
constexpr float nearZ = 0, farZ = 0, fov = 0;
// À VALIDER RENDERDOC — source PS, shader, Draw ou DrawIndexed et destination native
constexpr unsigned srvSlot = ~0u, vertices = 0;
// À VALIDER RENDERDOC — vitesse des objets, voitures et piétons ou masque réactif
// À VALIDER RENDERDOC — ordre, unicité et historique sur plusieurs trames avant activation
constexpr bool validated = false;
// clang-format on
} // namespace gta
