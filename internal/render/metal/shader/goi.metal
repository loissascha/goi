#include <metal_stdlib>
using namespace metal;

// Matches render.Vertex byte for byte, including the unaligned color.
struct Vertex {
    packed_float2 position;
    packed_float4 color;
    packed_float2 uv;
};

struct Varyings {
    float4 position [[position]];
    float4 color;
    float2 uv;
};

vertex Varyings goiVertex(uint i [[vertex_id]],
                          const device Vertex *vertices [[buffer(0)]],
                          constant float2 &size [[buffer(1)]]) {
    Vertex v = vertices[i];
    float2 p = float2(v.position) / size;
    return { float4(p.x * 2 - 1, 1 - p.y * 2, 0, 1), v.color, v.uv };
}

float4 tap(texture2d<float> atlas, uint2 p) {
    float4 c = atlas.read(p);
    return float4(c.rgb * c.a, c.a);
}

fragment float4 goiFragment(Varyings v [[stage_in]], texture2d<float> atlas [[texture(0)]],
                            constant uint4 &bounds [[buffer(0)]]) {
    constexpr sampler nearest(coord::normalized, address::clamp_to_edge, filter::nearest);
    if (bounds.z == 0) return v.color * atlas.sample(nearest, v.uv);
    float2 size = float2(atlas.get_width(), atlas.get_height());
    float2 p = clamp(v.uv * size - 0.5f, float2(bounds.xy), float2(bounds.zw - 1u));
    uint2 a = uint2(floor(p)), b = min(a + 1u, bounds.zw - 1u);
    float2 f = fract(p);
    float4 c = mix(mix(tap(atlas, a), tap(atlas, uint2(b.x, a.y)), f.x),
                   mix(tap(atlas, uint2(a.x, b.y)), tap(atlas, b), f.x), f.y);
    return v.color * float4(c.rgb / max(c.a, 1e-8f), c.a);
}
