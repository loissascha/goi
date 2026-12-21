// The atlas contains straight-alpha RGBA. Present premultiplied BGRA to
// DirectComposition, including the transparent hole for a native player.
cbuffer State : register(b0) {
    float2 viewport;
    float2 atlasSize;
    int4 bounds;
};
struct Vertex {
    float4 position : SV_Position;
    float4 color : COLOR;
    float2 uv : TEXCOORD;
};
Vertex vs(float2 p : POSITION, float4 tint : COLOR, float2 uv : TEXCOORD) {
    Vertex v;
    v.position = float4(p * float2(2,-2) / viewport + float2(-1,1), 0, 1);
    v.color = tint;
    v.uv = uv;
    return v;
}
Texture2D<float4> atlas : register(t0);
float4 tap(int2 p) {
    float4 c = atlas.Load(int3(p, 0));
    return float4(c.rgb * c.a, c.a);
}
float4 ps(Vertex v) : SV_Target {
    float2 p = v.uv * atlasSize;
    float4 c;
    if (bounds.z == 0) {
        c = tap(int2(clamp(floor(p), 0, atlasSize-1)));
    } else {
        p = clamp(p-0.5, float2(bounds.xy), float2(bounds.zw-1));
        int2 a = int2(floor(p)), b = min(a+1, bounds.zw-1);
        float2 f = frac(p);
        c = lerp(lerp(tap(a),tap(int2(b.x,a.y)),f.x),
                 lerp(tap(int2(a.x,b.y)),tap(b),f.x),f.y);
    }
    return c * float4(v.color.rgb,1) * v.color.a;
}
