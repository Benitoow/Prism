cbuffer Camera : register(b0) {
    row_major float4x4 inverseCurrent;
    row_major float4x4 previous;
    uint2 size;
    float2 jitter;
};
Texture2D<float> depth : register(t0);
RWTexture2D<float2> velocity : register(u0);

[numthreads(8,8,1)]
void main(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= size)) return;
    float2 uv = (float2(id.xy) + 0.5 - jitter) / size;
    float4 clip = float4(uv * float2(2,-2) + float2(-1,1), depth[id.xy], 1);
    float4 old = mul(mul(clip, inverseCurrent), previous);
    float2 oldUV = old.xy / max(old.w, 1e-6) * float2(0.5,-0.5) + 0.5;
    float2 v = (oldUV - uv) * size;
    velocity[id.xy] = old.w > 1e-6 && all(isfinite(v)) ? clamp(v,-65504,65504) : 0;
}
