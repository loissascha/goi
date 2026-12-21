//go:build !sdl3

package render

// ESFragmentShader samples the same straight-alpha atlas on GLES 3 and WebGL 2.
const ESFragmentShader = `#version 300 es
precision highp float;
precision highp int;
uniform highp sampler2D atlas;
uniform ivec4 bounds;
uniform ivec4 videoBox;
in vec4 tint;
in vec2 texcoord;
out vec4 pixel;
vec4 tap(ivec2 p) {
    vec4 c = texelFetch(atlas, p, 0);
    return vec4(c.rgb * c.a, c.a);
}
void main() {
    if (videoBox.z > 0) {
        vec2 uv = (gl_FragCoord.xy - vec2(videoBox.xy)) / vec2(videoBox.zw);
        pixel = any(lessThan(uv, vec2(0))) || any(greaterThan(uv, vec2(1)))
            ? vec4(0,0,0,1) : vec4(texture(atlas, uv).rgb, 1);
        return;
    }
    if (bounds.z == 0) {
        pixel = tint * texture(atlas, texcoord);
        return;
    }
    vec2 p = clamp(texcoord * vec2(textureSize(atlas, 0)) - 0.5,
                   vec2(bounds.xy), vec2(bounds.zw - 1));
    ivec2 a = ivec2(floor(p)), b = min(a + 1, bounds.zw - 1);
    vec2 f = fract(p);
    vec4 c = mix(mix(tap(a), tap(ivec2(b.x, a.y)), f.x),
                 mix(tap(ivec2(a.x, b.y)), tap(b), f.x), f.y);
    pixel = tint * vec4(c.rgb / max(c.a, 1e-8), c.a);
}`
