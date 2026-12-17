shader_type spatial;
render_mode unshaded, cull_disabled, depth_draw_never, fog_disabled;

uniform sampler2D art : source_color, filter_linear, repeat_disable;
uniform bool rain = false;

// One drop or flake supplies nine world-space centres. Only the triangle at
// each centre turns with the camera. A streak always hangs vertically.
void vertex() {
	vec3 right = INV_VIEW_MATRIX[0].xyz;
	vec3 up = rain ? vec3(0., 1., 0.) : INV_VIEW_MATRIX[1].xyz;
	VERTEX += right * (UV.x - 0.5) * (rain ? 0.6 : 1.);
	VERTEX += up * ((rain ? 1. : 0.5) - UV.y) * (rain ? 10. : 1.);
	// The rain triangle covers the centre 40% of its texture at its foot.
	UV.x = rain ? (0.3 + UV.x * 0.4) : (1.0 - UV.x);
}

void fragment() {
	vec4 sample_color = texture(art, UV);
	ALBEDO = sample_color.rgb;
	ALPHA = sample_color.a;
}
