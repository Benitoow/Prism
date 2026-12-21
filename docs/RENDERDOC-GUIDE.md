# Offline RenderDoc checklist

Use only authorized GTA V Legacy Story Mode sessions offline. Never attach RenderDoc to FiveM, GTA Online or protected sessions. Stop if capture is blocked. Remove the research proxy first. Keep validated false and Jitter=0. Fixture values are synthetic.

## Start with the repository fixture

Install RenderDoc x64 and rebuild with tools/build.ps1. Run tools/capture-fixture.ps1. It launches only the synthetic WARP program, writes a fresh capture under build/captures and checks XML dispatch events. Inspect compute dispatches rather than the backbuffer thumbnail because the result is off-screen.

## Establish a baseline

Record game version, driver, DX11, output resolution, scaling and antialiasing. Try 1920 × 1200 with MSAA off, a lower internal scale, visible minimap, fences, foliage and traffic.

If official launch permits it, use [RenderDoc](https://github.com/baldurk/renderdoc) Launch Application with the Legacy executable and working directory. Confirm D3D11 and the displayed capture key. Save captures locally while still, panning and with the HUD hidden. Repeat at a second ratio. Resource and event IDs are capture-specific.

## Trace the final image

Start at Present in Event Browser. Inspect the backbuffer before and after the last draws. Compare Pixel History on the minimap and road. Identify the first UI draw and last complete frame without UI. Compare the HUD-free capture to reject postprocessing false positives.

Follow producers in Resource Inspector and Pipeline State. Check that the PS input changes with internal resolution while the OM target stays native. Record draw type, counts, first vertex, viewport, scissor, resource and view formats, PS slot and shader identity. Require a unique match.

If color and depth come from separate passes, record both and adapt the capture logic. UNORM, sRGB and HDR may need explicit conversion.

## Depth and motion

Inspect the opaque geometry DSV. Adjust depth display range and compare silhouettes. Check clear values, comparison function and distances for reversed Z. Record typeless family, samples, mips, SRV availability and last event before clearing. The fixture assumes a simple R32 copy. D24S8 and MSAA require changes.

Compare motion blur on and off. Look for two channels moving with cars under a static camera. Measure sign, units, scale and jitter. Without reliable velocity, plan a reactive mask and evaluate trails.

## Camera buffers

Compare VS constant buffers across objects and camera poses. Reject per-object transforms. Verify perspective and FOV coefficients, multiplication order and transposition by projecting several points. Record byte counts, view and projection offsets, near/far planes, vertical FOV and distance units. Trace Map, Unmap, UpdateSubresource and VSSetConstantBuffers. Writes before binding require additional tracking.

## Report and retest

Update [gta5_signatures.h](../capture/gta5_signatures.h) with renderW/renderH, color/depth view formats, vsSlot, bytes, offset, viewOffset, nearZ, farZ, fov, srvSlot and vertices. Add shader discrimination where needed. Never use capture event IDs as signatures. Extend the wrappers and tests for DrawIndexed or Dispatch before changing the gate.

Rebuild and run CTest. Compare clean, forwarding and observation modes. Verify pre-HUD color, depth alignment, neutral static motion and previous-minus-current direction. Test menus, resize, camera changes and HUD sharpness. Evaluate jitter last. Return to forwarding at the first artifact.
