cbuffer Params : register(b0) {
 uint2 size; uint2 target; uint2 origin; uint2 padding;
};
Texture2D<float4> image : register(t0);
Texture2D<float4> old : register(t1);
RWTexture2D<float4> result : register(u0);
RWTexture2D<float2> velocity : register(u1);
SamplerState linearClamp : register(s0);
float lum(float3 c) { return dot(c,float3(.21,.72,.07)); }
int2 bound(int2 p) { return clamp(p,int2(0,0),int2(size)-1); }
float3 source(int2 p) { return image[bound(p)+origin].rgb; }
#ifdef PREPARE
groupshared float2 flow;
[numthreads(8,8,1)]
void main(uint3 id:SV_DispatchThreadID, uint lane:SV_GroupIndex) {
 int2 p=id.xy;
 if(lane==0) {
   float best=1e6;
   int2 shift=0;
   [unroll] for(int step=4;step>=1;step/=2) {
     int2 center=shift;
     [loop] for(int y=-1;y<=1;y++) [loop] for(int x=-1;x<=1;x++){
       int2 d=center+int2(x,y)*step;
       float e=.001*dot(float2(d),float2(d));
       [unroll] for(int i=0;i<9;i++){
         int2 q=p+int2(i%3,i/3)*3;
         float3 a=source(q);
         e+=abs(lum(a*a)-lum(old[bound(q+d)].rgb));
       }
       if(e<best){best=e;shift=d;}
     }
   }
   flow=best<1.2?float2(shift):0;
 }
 GroupMemoryBarrierWithGroupSync();
 if(all(p<int2(size))) {
   float3 a=source(p);
   result[p]=float4(a*a,1);
   velocity[p]=flow;
 }
}
#else
[numthreads(8,8,1)]
void main(uint3 id:SV_DispatchThreadID){
 if(any(id.xy>=target+2*padding))return;
 int2 p=int2(id.xy)-int2(padding);
 float3 c=0;
 if(all(p>=0)&&all(p<int2(target))){
 #ifdef RESOLVE
 c=sqrt(saturate(image[p].rgb));
 #else
 float2 texel=1.0/float2(size+2*origin);
 uint w,h;image.GetDimensions(w,h);
 texel=1.0/float2(w,h);
 float2 uv=(origin+(p+.5)*size/target)*texel;
 float2 dx=float2(texel.x,0),dy=float2(0,texel.y);
 c=image.SampleLevel(linearClamp,uv,0).rgb;
 float3 avg=(image.SampleLevel(linearClamp,uv-dx,0).rgb+image.SampleLevel(linearClamp,uv+dx,0).rgb+
 image.SampleLevel(linearClamp,uv-dy,0).rgb+image.SampleLevel(linearClamp,uv+dy,0).rgb)*.25;
 c=saturate(c+clamp(.45*(c-avg),-.06,.06));
 #endif
 }
 result[id.xy]=float4(c,1);
}
#endif
