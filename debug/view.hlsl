cbuffer View : register(b0) {
    uint2 inputSize;
    uint2 outputSize;
    uint mode;
    uint jitterEnabled;
    float2 jitter;
};
Texture2D<float4> color : register(t0);
Texture2D<float> depth : register(t1);
Texture2D<float2> velocity : register(t2);
RWTexture2D<float4> target : register(u0);

[numthreads(8,8,1)]
void main(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= outputSize)) return;
    uint2 p = (id.xy * inputSize + inputSize / 2) / outputSize;
    float3 c = color[p].rgb;
    if (mode == 2) c = depth[p].xxx;
    if (mode == 3) c = float3(saturate(0.5 + velocity[p] / 32), 0.5);
    if (mode == 4 && id.y < 24)
        c = jitterEnabled ? float3(jitter + 0.5, 1) : float3(1,0,0);
    target[id.xy] = float4(c,1);
}
