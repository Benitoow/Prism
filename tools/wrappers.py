"""Generate typed forwarding methods from the selected local Windows SDK."""
import pathlib
import re
import sys

sdk = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
hooks = {"Map", "Unmap", "UpdateSubresource", "OMSetRenderTargets", "Present",
         "VSSetConstantBuffers", "GetImmediateContext", "ResizeBuffers", "Draw", "PSSetShaderResources"}
for interface, header in [("ID3D11Device", "um/d3d11.h"),
                          ("ID3D11DeviceContext", "um/d3d11.h"),
                          ("IDXGISwapChain", "shared/dxgi.h")]:
    source = (sdk / header).read_text(encoding="utf-8-sig", errors="replace")
    table = source.split("typedef struct " + interface + "Vtbl")[1].split("END_INTERFACE")[0]
    table = re.sub(r"/\*.*?\*/", "", table, flags=re.S)
    methods = re.findall(r"(\w+)\s*\(\s*STDMETHODCALLTYPE\s*\*(\w+)\s*\)\s*\((.*?)\);", table, re.S)
    lines = []
    for ret, name, args in methods[3:]:
        args = re.sub(r"\b_\w+_(?:\s*\((?:[^()]|\([^()]*\))*\))?", "", args)
        args = " ".join(args.split()).split(",")[1:]
        names = [re.search(r"(\w+)\s*(?:\[.*?\])?$", a)[1] for a in args]
        impl = name if name in hooks else "base->" + name
        if name in hooks:
            impl = "on" + name
        lines.append(f"{ret} STDMETHODCALLTYPE {name}({','.join(args)}) override "
                     f"{{ return {impl}({','.join(names)}); }}")
    (out / (interface + ".inc")).write_text("\n".join(lines))
