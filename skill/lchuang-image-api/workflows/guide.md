# Visual workflow guide
Choose only the applicable workflow. The executable adds a compact matching constraint; Codex should plan the creative direction and preserve explicit user intent.

| workflow | Plan before generating |
|---|---|
| commercial-poster | Hero product, hierarchy, framing, negative space, brand palette, exact supplied copy; no invented brand or hardware specs. |
| product-detail | Shared original references across every task, product identity, consistent palette/light/type, distinct panel purpose. Main, scene, detail, feature, size and benefits only with verified specifications. |
| product-photography | Camera angle, materials, reflections, controlled lights, surface, realistic shadows, uncluttered framing. |
| product-macro | Reference-supported close-ups, material detail and believable depth of field; never invent hidden components. |
| editorial-layout | Exact supplied copy, reading order, grids, margins and room for precise later typesetting. |
| architecture | Accurate perspective, material scale, coherent environmental lighting; no invented dimensions. |
| brand-identity | Respect supplied logo and brand standards. For pixel-perfect logos use source assets/compositing rather than regenerated lettering. |
| social-media | Platform, ratio, safe margins, mobile hierarchy and legibility. |
| cinematic | Narrative moment, camera placement, coherent grading, atmosphere and lighting. |
| portrait | Identity, natural anatomy, pose, wardrobe, lens and light as requested. |
| landscape | Spatial layers, horizon, atmospheric perspective and realistic natural light. |
| illustration | Medium, visual vocabulary, line work, palette and explicit stylistic constraints. |
| image-edit | State exactly what changes and what must remain unchanged; use original source as reference. |
| background-removal | Keep original subject and edge detail; request transparent output only on supported model. Pixel-perfect extraction is not guaranteed by a generative model. |
| restoration | Repair requested damage, retain original identity, authentic texture and meaningful content. |

For series: establish a shared style brief in the JSON defaults and reference file list, then create distinct task prompts that repeat only necessary constraints. Never add unsupported performance, size, battery, certification, competitor or price claims. Review each output against the references; label unknown or concept artwork. Do not auto-regenerate after QA.
