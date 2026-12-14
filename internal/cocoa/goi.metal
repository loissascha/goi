#include <metal_stdlib>
using namespace metal;

// Matches goi.Vertex byte for byte, including the unaligned color.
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

fragment float4 goiFragment(Varyings v [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
    constexpr sampler nearest(coord::normalized, address::clamp_to_edge, filter::nearest);
    return float4(v.color.rgb, v.color.a * atlas.sample(nearest, v.uv).a);
}
