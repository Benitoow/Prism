cbuffer Params : register(b0) {
    uint2 size;
    uint2 target;
    uint2 origin;
    uint2 padding;
    uint2 canvas;
    float sharpness;
    uint resetHistory;
};
Texture2D<float4> image : register(t0);
Texture2D<float4> old : register(t1);
RWTexture2D<float4> result : register(u0);
RWTexture2D<float2> velocity : register(u1);
SamplerState linearClamp : register(s0);

float lum(float3 c) { return dot(c, float3(.2126, .7152, .0722)); }
int2 bound(int2 p) { return clamp(p, int2(0,0), int2(size)-1); }

#ifdef PREPARE
// Parallel 3x3 search over an 8x8 tile. All lanes hit every barrier.
groupshared float tile[64];
groupshared float error[9];
groupshared int2 shift;

[numthreads(8,8,1)]
void main(uint3 id : SV_DispatchThreadID, uint lane : SV_GroupIndex,
          uint3 group : SV_GroupID) {
    int2 p = id.xy;
    float3 c = image[bound(p) + origin].rgb;
    float3 rgbLinear = c*c;
    tile[lane] = lum(rgbLinear);
    if (lane == 0) shift = 0;
    GroupMemoryBarrierWithGroupSync();

    int2 offset = int2(lane % 3, lane / 3) - 1;
    [unroll] for (int step=4; step>=1; step/=2) {
        if (lane < 9) {
            int2 d = shift + offset*step;
            float e = .001 * dot(float2(d),float2(d));
            [unroll] for (uint i=0; i<16; i++) {
                int2 s = int2(2*(i%4) + (i/4)%2, 2*(i/4) + i%2);
                int2 q = int2(group.xy)*8 + s + d;
                e += abs(tile[s.y*8+s.x] - lum(old[bound(q)].rgb));
            }
            error[lane] = e;
        }
        GroupMemoryBarrierWithGroupSync();
        if (lane == 0) {
            uint best=4;
            [unroll] for (uint j=0; j<9; j++)
                if (error[j] < error[best]) best=j;
            shift += (int2(best%3,best/3)-1)*step;
        }
        GroupMemoryBarrierWithGroupSync();
    }
    if (all(id.xy < size)) {
        float residual = abs(tile[lane] - lum(old[bound(p+shift)].rgb));
        float still = abs(tile[lane] - lum(old[p].rgb));
        // Reject disocclusions and protect stationary details such as HUD text.
        bool unreliable = resetHistory || residual > .14 || still+.015 < residual;
        result[p] = float4(rgbLinear,1);
        velocity[p] = unreliable ? 0 : float2(shift);
    }
}
#else
float3 sampleClient(float2 p, float2 inv) {
    // Limit the bilinear footprint to the client rectangle, including at the edges.
    float2 xy = clamp(p, .5, float2(size)-.5);
    return image.SampleLevel(linearClamp,(origin+xy)*inv,0).rgb;
}

[numthreads(8,8,1)]
void main(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= canvas)) return;
    int2 p = int2(id.xy)-int2(padding);
    float3 c = 0;
    if (all(p>=0) && all(p<int2(target))) {
#ifdef RESOLVE
        c = sqrt(saturate(image[p].rgb));
#else
        uint w,h;
        image.GetDimensions(w,h);
        float2 inv = 1.0/float2(w,h);
        float2 xy = (p+.5)*size/target;
        c = sampleClient(xy,inv);
        if (sharpness>0) {
            float3 l=sampleClient(xy-float2(1,0),inv);
            float3 r=sampleClient(xy+float2(1,0),inv);
            float3 u=sampleClient(xy-float2(0,1),inv);
            float3 d=sampleClient(xy+float2(0,1),inv);
            float3 lo=min(c,min(min(l,r),min(u,d)));
            float3 hi=max(c,max(max(l,r),max(u,d)));
            float weight=sharpness*(1-.65*saturate(lum(hi-lo)));
            float3 detail=clamp(weight*(c-.25*(l+r+u+d)),-.065,.065);
            c=clamp(c+detail,lo,hi);
        }
#endif
    }
    result[id.xy]=float4(c,1);
}
#endif
