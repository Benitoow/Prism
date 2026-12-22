// shaders_test.go compiles this file into shaders/. gpu.go lists the entry points.
#define SAMPLER "StaticSampler(s0, filter=FILTER_MIN_MAG_MIP_LINEAR, addressU=TEXTURE_ADDRESS_CLAMP, addressV=TEXTURE_ADDRESS_CLAMP, addressW=TEXTURE_ADDRESS_CLAMP)"
#define COMPUTE "RootConstants(num32BitConstants=10, b0), DescriptorTable(SRV(t0, numDescriptors=4), UAV(u0, numDescriptors=4)), " SAMPLER
#define GRAPHICS "RootConstants(num32BitConstants=10, b0), DescriptorTable(SRV(t0)), " SAMPLER

cbuffer Params : register(b0) {
    uint2 size;      // image read by this pass
    uint2 target;    // scaled image, or grid of the motion passes
    uint2 padding;   // centers the scaled image on the display
    float scale;     // image pixels per texel of the motion passes
    float anchor;    // moment between the images: 0 is the previous one, 1 is now
    float sharpness;
    uint flag;       // no usable previous image
};
SamplerState linearClamp : register(s0);

float lum(float3 c) { return dot(c, float3(.299, .587, .114)); }
float widest(float3 c) { return max(c.r, max(c.g, c.b)); }
bool inside(float2 uv) { return all(abs(uv-.5) <= .5); }

// ---- Both images at 1/2, 1/4, 1/8 and 1/16 size in one dispatch.
//   x   brightness now
//   y   brightness before
//   z   share of the area that changed
// Resting pixels brighter or darker than everything that changed around them
// belong to the interface. They hardly count, so the scenery behind text stays
// readable.
Texture2D<float4> newer : register(t0);
Texture2D<float4> older : register(t1);
RWTexture2D<unorm float4> level1 : register(u0);
RWTexture2D<unorm float4> level2 : register(u1);
RWTexture2D<unorm float4> level3 : register(u2);
RWTexture2D<unorm float4> level4 : register(u3);
groupshared float4 cell[64];
groupshared uint darkest, brightest, moved;  // changed pixels of the group

float4 total(uint lane, uint step) {
    return cell[lane] + cell[lane+step] + cell[lane+8*step] + cell[lane+9*step];
}
float4 summary(float4 sum, float pixels) { return float4(sum.xy/sum.z, sum.w/pixels, 0); }

[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void pyramid(uint3 id : SV_DispatchThreadID, uint3 at : SV_GroupThreadID,
             uint lane : SV_GroupIndex, uint3 group : SV_GroupID) {
    uint i, ignored;
    float3 pixel[4];  // now, before and whether they differ
    if (lane == 0) { darkest = 65535; brightest = moved = 0; }
    GroupMemoryBarrierWithGroupSync();
    float low = 1, high = 0, count = 0;
    [unroll] for (i=0; i<4; i++) {
        uint2 p = min(id.xy*2 + uint2(i&1, i>>1), size-1);
        float3 n = newer[p].rgb, b = older[p].rgb;
        pixel[i] = float3(lum(n), lum(b), widest(abs(n-b)) > .007);
        count += pixel[i].z;
        low = min(low, pixel[i].z ? min(pixel[i].x, pixel[i].y) : 1);
        high = max(high, pixel[i].z ? max(pixel[i].x, pixel[i].y) : 0);
    }
    if (count) {
        InterlockedMin(darkest, uint(low*65535), ignored);
        InterlockedMax(brightest, uint(high*65535), ignored);
        InterlockedAdd(moved, uint(count), ignored);
    }
    GroupMemoryBarrierWithGroupSync();
    float4 sum = 0;
    [unroll] for (i=0; i<4; i++) {
        float beyond = max(darkest/65535. - pixel[i].x, pixel[i].x - brightest/65535.);
        float weight = pixel[i].z || moved < 16 ? 1 : lerp(1, .05, smoothstep(.02, .06, beyond));
        sum += float4(pixel[i].xy*weight, weight, pixel[i].z);
    }
    level1[id.xy] = summary(sum, 4);
    cell[lane] = sum;
    GroupMemoryBarrierWithGroupSync();
    if (all((at.xy & 1) == 0)) level2[id.xy/2] = summary(sum = total(lane, 1), 16);
    GroupMemoryBarrierWithGroupSync();
    if (all((at.xy & 1) == 0)) cell[lane] = sum;
    GroupMemoryBarrierWithGroupSync();
    if (all((at.xy & 3) == 0)) level3[id.xy/4] = summary(sum = total(lane, 2), 64);
    GroupMemoryBarrierWithGroupSync();
    if (all((at.xy & 3) == 0)) cell[lane] = sum;
    GroupMemoryBarrierWithGroupSync();
    if (lane == 0) level4[group.xy] = summary(total(0, 4), 256);
}

// ---- Motion. A vector is the way content moved since the previous image, in
// image pixels. The position it is stored at refers to the anchor moment.
//   x, y   motion
//   z      error relative to the contrast of the content
//   w      1 when only the new image shows the content, -1 for the old one
Texture2D<float4> both : register(t0);
Texture2D<float4> blocks : register(t1);
Texture2D<float4> last : register(t2);
RWTexture2D<float4> field : register(u0);

static const int spacing = 4;        // texels between vectors
static const float reliable = .1;    // relative error of a trustworthy block
static const float unknown = .04;    // cost of content that cannot be compared

struct Comparison {
    float cost;
    float evidence;  // something was at the old place, left it and is at the new one
    float seen;      // both places show the moving content
    float y;
};
Comparison compare(float2 p, float2 v) {
    float2 a = (p - anchor*v)/size, b = (p + (1-anchor)*v)/size;
    float4 from = both.SampleLevel(linearClamp, a, 0), to = both.SampleLevel(linearClamp, b, 0);
    float2 moves = saturate(4*float2(from.z, to.z));
    // Resting content that looks like neither state of the other place belongs
    // to the interface. It hides the motion instead of contradicting it.
    float covered = (1-moves.x)*moves.y*smoothstep(.05, .1, abs(from.y - to.y))
                  + (1-moves.y)*moves.x*smoothstep(.05, .1, abs(to.x - from.x));
    float d = abs(from.y - to.x), limit = lerp(1, unknown, covered);
    Comparison c;
    c.cost = min(d, limit);
    c.evidence = .5*moves.x*moves.y*min(abs(from.x - from.y), abs(to.x - to.y));
    c.seen = d <= limit;
    c.y = to.x;
    if (!inside(a) || !inside(b)) { c.cost = unknown; c.evidence = c.seen = 0; }
    return c;
}
// Sixteen of 8x8 texels, two in every row and column. Thin lines cannot hide.
float2 windowPoint(float2 center, uint i) { return center + float2(i%8, (3*i + i/8*4)%8) - 3.5; }

float restError(float2 center) {
    float sum = 0;
    [unroll] for (uint i=0; i<16; i++) {
        float4 c = both.SampleLevel(linearClamp, windowPoint(center, i)/size, 0);
        sum += abs(c.x - c.y);
    }
    return sum/16;
}
// Half of the window. Credit rewards vectors along which something moved.
float blockError(float2 center, float2 v, float credit, uint first) {
    float sum = 0;
    [unroll] for (uint i=0; i<8; i++) {
        Comparison c = compare(windowPoint(center, first + i), v);
        sum += c.cost - credit*c.evidence;
    }
    return sum/16;
}
// What the images show at the block itself has to move along as well. A vector
// could otherwise point at empty places on both sides of an object.
float leaves(float2 center, float2 v) {
    float sum = 0;
    [unroll] for (uint i=0; i<16; i++) {
        float2 p = windowPoint(center, i), next = (p + v)/size, previous = (p - v)/size;
        float2 here = both.SampleLevel(linearClamp, p/size, 0).xy;
        sum += inside(next) ? abs(here.y - both.SampleLevel(linearClamp, next, 0).x) : unknown;
        sum += inside(previous) ? abs(here.x - both.SampleLevel(linearClamp, previous, 0).y) : unknown;
    }
    return sum/32;
}
// The error of a vector relative to the contrast it was measured on.
float doubt(float2 center, float2 v) {
    float error = 0, sum = 0, squares = 0, seen = 0;
    [unroll] for (uint i=0; i<16; i++) {
        Comparison c = compare(windowPoint(center, i), v);
        error += c.seen*c.cost;
        sum += c.seen*c.y; squares += c.seen*c.y*c.y;
        seen += c.seen;
    }
    if (seen < 4) return 1;
    return error/seen/(sqrt(max(squares/seen - sum*sum/(seen*seen), 0)) + .02);
}

static const float2 sides[4] = {float2(1,0), float2(-1,0), float2(0,1), float2(0,-1)};

// The coarsest level tries every whole vector up to 8 texels. One group works
// on one block, because so few blocks would leave most of the GPU idle.
groupshared uint winner;  // error and number of the best vector
static const uint resting = 511;

uint ranked(float e, uint number) { return uint((e + .01)*1e6) << 9 | number; }
float2 numbered(uint number) { return number == resting ? 0 : float2(number%17, number/17) - 8; }
uint tried(float2 center, float2 v, uint number) {
    uint result = ~0u;
    float e = .002*length(v) + blockError(center, v, 0, 0);
    // Errors only grow while they add up, so a losing vector stops early.
    [branch] if (ranked(e, 0) < winner) {
        e += blockError(center, v, 0, 8);
        [branch] if (ranked(e, 0) < winner) result = ranked(e + leaves(center, v), number);
    }
    return result;
}

[RootSignature(COMPUTE)]
[numthreads(64,1,1)]
void explore(uint3 block : SV_GroupID, uint lane : SV_GroupIndex) {
    float2 center = (block.xy + .5) * spacing;
    float rest = restError(center) - .001;  // prefer rest when both fit
    uint count = rest < .0008 ? 0 : 5;
    if (lane == 0) winner = ranked(rest, resting);
    GroupMemoryBarrierWithGroupSync();
    [loop] for (uint i=0; i<count; i++)
        if (lane + 64*i < 289) InterlockedMin(winner, tried(center, numbered(lane + 64*i), lane + 64*i));
    GroupMemoryBarrierWithGroupSync();
    float2 best = numbered(winner & 511);
    GroupMemoryBarrierWithGroupSync();
    if (lane < 4 && count) InterlockedMin(winner, tried(center, best + .5*sides[lane], lane));
    else if (lane == 4) InterlockedMin(winner, (winner & ~511u) | 4);
    GroupMemoryBarrierWithGroupSync();
    uint side = winner & 511;
    if (lane == 0) field[block.xy] = float4((best + (side < 4 ? .5*sides[side] : 0))*scale, 0, 0);
}

// Coarse-to-fine block matching with overlapping 8x8 texel windows. All
// candidates share one loop, because the compiler copies each comparison.
[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void search(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= target)) return;
    float2 center = (id.xy + .5) * spacing;
    float rest = restError(center) - .001;
    // Where nothing changed, only an object that was on one side before and is
    // on the other side now can be here in between. That takes evidence.
    bool still = rest < .0008;
    float lowest = still ? -.003 : 1;
    float2 best = 0, middle = 0, coarse[4];
    int2 limit;
    blocks.GetDimensions(limit.x, limit.y);
    int2 corner = int2(floor((id.xy + .5)*.5 - .5));
    // Whole texels filter both images alike, so thin objects can match.
    [unroll] for (uint n=0; n<4; n++)
        coarse[n] = round(blocks[clamp(corner + int2(n&1, n>>1), 0, limit-1)].xy/scale);

    // Steps: 0-3 coarser vectors, 4-7 around the best, because a coarse vector
    // can be a step off, 8 previous vector, 9-20 ever closer around the best.
    // Coarser levels need no fractions, except to round well.
    const uint end = scale > 2 ? 13 : 21;
    [loop] for (uint i=0; i<end; i++) {
        float2 v;
        float penalty = 0;
        bool again = false;
        if (i < 4) {
            v = coarse[i];
            [unroll] for (uint j=0; j<3; j++) again = again || (j < i && all(v == coarse[j]));
        } else if (i == 8) {
            if (still && !any(best)) break;
            if (!still && rest <= lowest) { lowest = rest; best = 0; }
            v = last.SampleLevel(linearClamp, (id.xy+.5)/target, 0).xy/scale;
            penalty = .001;
            again = still;
        } else {
            uint turn = i < 8 ? i - 4 : i - 9;
            if (turn%4 == 0) middle = best;
            v = middle + sides[turn%4]*(i < 8 ? 1 : .5/(1 << turn/4));
        }
        if (again) continue;
        float e = penalty + blockError(center, v, still, 0);
        [branch] if (e < lowest || still) {
            e += blockError(center, v, still, 8);
            if (e < lowest) { lowest = e; best = v; }
        }
    }
    bool rests = still && !any(best);
    field[id.xy] = float4(best*scale, rests || scale > 2 ? 0 : doubt(center, best), 0);
}

bool same(float2 a, float2 b) { return length(a-b) <= 1 + .1*length(a); }

// Whether a reliable block at p moves by v. All values are in texels.
bool belongs(float2 p, float2 v) {
    float4 other = blocks[min(uint2(max(p, 0)/spacing), target-1)];
    return other.z < reliable && same(v, other.xy/scale);
}

// Blocks without a match are usually visible in one image only: at the border,
// beside the interface and around moving objects. They take the motion of a
// reliable neighbour when the image border or the content on the opposite side
// explains which image hides them. Scenery is hidden more often than objects,
// so the motion that dominates the surroundings wins.
[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void fill(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= target)) return;
    float4 best = blocks[id.xy];
    if (best.z < reliable) { field[id.xy] = best; return; }
    float2 center = (id.xy + .5) * spacing;
    float3 found[8], far[8];  // motion and distance, zero without a neighbour
    uint i, j;
    [loop] for (i=0; i<8; i++) {
        int2 direction = int2(i < 3 ? -1 : i < 5 ? 0 : 1, i < 3 ? int(i)-1 : i < 5 ? int(i)*2-7 : int(i)-6);
        found[i] = 0;
        [loop] for (int distance=1; distance<=12 && !found[i].z; distance++) {
            int2 q = int2(id.xy) + direction*distance;
            if (all(q >= 0) && all(q < int2(target)) && blocks[q].z < reliable)
                found[i] = float3(blocks[q].xy/scale, distance);
        }
        float4 other = blocks[clamp(int2(id.xy) + direction*24, 0, int2(target)-1)];
        far[i] = float3(other.xy/scale, other.z < reliable);
    }
    [loop] for (i=0; i<8; i++) {
        if (!found[i].z) continue;
        float2 v = found[i].xy, u = found[7-i].xy;
        float2 a = center - anchor*v, b = center + (1-anchor)*v;
        bool other = found[7-i].z && !same(v, u);
        bool hiddenBefore = !inside(a/size) || (other && belongs(a + anchor*u, u));
        bool hiddenNow = !inside(b/size) || (other && belongs(b - (1-anchor)*u, u));
        float e = doubt(center, v), side = 0;
        if (hiddenBefore != hiddenNow && e > reliable) {
            e = 2*reliable;
            [loop] for (j=0; j<8; j++)
                e -= .1*reliable*((found[j].z && same(v, found[j].xy)) + (far[j].z && same(v, far[j].xy)));
            side = hiddenBefore ? 1 : -1;
        }
        e += .02*reliable*found[i].z;
        if (e < best.z) best = float4(v*scale, e, side);
    }
    field[id.xy] = best;
}

// Each half-size texel takes the surrounding vector that explains it best, so
// motion follows object edges and the interface instead of the block grid.
static const float2 cross5[5] = {float2(0,0), float2(1,1), float2(-1,1), float2(1,-1), float2(-1,-1)};

void choose(float2 p, float4 c, float penalty, bool still, inout float4 best) {
    float e = 0, side = 0;
    [unroll] for (uint i=0; i<5; i++) {
        Comparison one = compare(p + cross5[i], c.xy/scale);
        e += .2*(one.cost - (still ? one.evidence : 0));
    }
    if (abs(c.w) > .5) {
        if (e > .012) { e = .012; side = sign(c.w); }
    } else if (c.z < reliable && e > 0) e *= .2;  // the whole block agrees
    e += penalty;
    if (e < best.z) best = float4(c.xy, e, side);
}

[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void refine(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= size)) return;
    int2 limit;
    blocks.GetDimensions(limit.x, limit.y);
    float2 p = id.xy + .5, position = p/spacing;
    int2 corner = int2(floor(position - .5));
    float4 best = 0, near[4], low = 1e5, high = -1e5;
    uint i;
    [unroll] for (i=0; i<4; i++) {
        near[i] = blocks[clamp(corner + int2(i&1, i>>1), 0, limit-1)];
        low = min(low, near[i]);
        high = max(high, near[i]);
    }
    if (!any(low.xy) && !any(high.xy)) { field[id.xy] = 0; return; }
    [unroll] for (i=0; i<5; i++) {
        float4 c = both.SampleLevel(linearClamp, (p + cross5[i])/size, 0);
        best.z += .2*abs(c.x - c.y);
    }
    bool still = best.z < .002;
    choose(p, blocks.SampleLevel(linearClamp, position/limit, 0), .0006, still, best);
    // Where the surrounding blocks agree, the vector between them is enough.
    [branch] if (any(high.xy - low.xy > .5) || low.w != high.w)
        [loop] for (i=0; i<4; i++) choose(p, near[i], .0008, still, best);
    field[id.xy] = best;
}

// ---- Vectors for AMD, from the current image back to the previous one.
Texture2D<float4> motion : register(t2);
RWTexture2D<float2> velocity : register(u0);

[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void vectors(uint3 id : SV_DispatchThreadID) {
    velocity[id.xy] = flag ? 0 : -motion[id.xy/2].xy;
}

// ---- The image at the anchor moment between the previous and the current one.
RWTexture2D<unorm float4> middle : register(u0);

float differs(float3 a, float3 b) { return widest(abs(a - b)); }
float alike(float3 a, float3 b) { return 1 - smoothstep(.03, .1, differs(a, b)); }

// Catmull-Rom filter from five samples. Plain linear samples between pixels are
// soft, so created images would pulse among the sharp real ones.
float3 crisp(Texture2D<float4> source, float2 p) {
    float2 middle = floor(p - .5) + .5, f = p - middle;
    float2 before = f*(-.5 + f*(1 - .5*f)), after = f*f*(-.5 + .5*f);
    float2 second = f*(.5 + f*(2 - 1.5*f)), inner = 1 - before - after;
    float2 low = (middle - 1)/size, mid = (middle + second/inner)/size, high = (middle + 2)/size;
    float4 sum = 0;
    sum += float4(source.SampleLevel(linearClamp, mid, 0).rgb, 1) * inner.x*inner.y;
    sum += float4(source.SampleLevel(linearClamp, float2(low.x, mid.y), 0).rgb, 1) * before.x*inner.y;
    sum += float4(source.SampleLevel(linearClamp, float2(high.x, mid.y), 0).rgb, 1) * after.x*inner.y;
    sum += float4(source.SampleLevel(linearClamp, float2(mid.x, low.y), 0).rgb, 1) * inner.x*before.y;
    sum += float4(source.SampleLevel(linearClamp, float2(mid.x, high.y), 0).rgb, 1) * inner.x*after.y;
    return saturate(sum.rgb/sum.a);
}

[RootSignature(COMPUTE)]
[numthreads(8,8,1)]
void blend(uint3 id : SV_DispatchThreadID) {
    if (any(id.xy >= size)) return;
    float2 p = id.xy + .5;
    float4 m = motion[uint2(p*target/size)];
    float2 start = p - anchor*scale*m.xy, end = p + (1-anchor)*scale*m.xy;
    float2 from = start/size, to = end/size;
    float3 a = older.SampleLevel(linearClamp, from, 0).rgb;
    float3 b = newer.SampleLevel(linearClamp, to, 0).rgb;
    float3 current = newer[id.xy].rgb, past = older[id.xy].rgb;
    // What the other image shows at the same two places.
    float3 left = newer.SampleLevel(linearClamp, from, 0).rgb;
    float3 ahead = older.SampleLevel(linearClamp, to, 0).rgb;
    // A resting sample that resembles nothing here belongs to the interface. It
    // must not be dragged along. The plain average is the last resort.
    float trustA = max(smoothstep(.004, .03, differs(a, left)), max(alike(a, current), alike(a, past)));
    float trustB = max(smoothstep(.004, .03, differs(b, ahead)), max(alike(b, current), alike(b, past)));
    // The closer image needs less movement, so mistakes show less in it.
    float weightA = inside(from) ? (1 - saturate(m.w)) * trustA * (1 - anchor) : 0;
    float weightB = inside(to) ? (1 - saturate(-m.w)) * trustB * anchor : 0;
    float3 c = (crisp(older, start)*weightA + crisp(newer, end)*weightB + .001*(current+past))/(weightA + weightB + .002);
    // Unchanged pixels are interface elements or resting scenery. Keep them
    // exact, unless an object crossed an even background here in between.
    float changed = smoothstep(.004, .02, differs(current, past));
    float object = min(differs(a, current), differs(b, current));
    float ground = max(differs(left, current), differs(ahead, current));
    float crossed = alike(a, b) * smoothstep(0, .02, .3*object - ground);
    middle[id.xy] = float4(lerp(current, c, max(changed, crossed)), 1);
}

// ---- Scaling and sharpening straight into the display image.
Texture2D<float4> image : register(t0);

[RootSignature(GRAPHICS)]
float4 cover(uint id : SV_VertexID) : SV_Position {
    return float4(id == 1 ? 3 : -1, id == 2 ? -3 : 1, 0, 1);
}

float3 at(float2 xy) { return image.SampleLevel(linearClamp, xy/size, 0).rgb; }

// The viewport limits this pass to the scaled image.
[RootSignature(GRAPHICS)]
float4 enlarge(float4 position : SV_Position) : SV_Target {
    float2 xy = (position.xy - padding) * size / target;
    float3 c = at(xy);
    if (sharpness > 0) {
        float3 l=at(xy-float2(1,0)), r=at(xy+float2(1,0));
        float3 u=at(xy-float2(0,1)), d=at(xy+float2(0,1));
        float3 lo=min(c,min(min(l,r),min(u,d)));
        float3 hi=max(c,max(max(l,r),max(u,d)));
        float weight=sharpness*(1-.65*saturate(lum(hi-lo)));
        float3 edge=clamp(weight*(c-.25*(l+r+u+d)),-.065,.065);
        c=clamp(c+edge,lo,hi);
    }
    return float4(c,1);
}
